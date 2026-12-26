package hub

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"

	"github.com/armen181/Tapo/internal/media"
	mt "github.com/armen181/Tapo/internal/media/mediatest"
	"github.com/armen181/Tapo/internal/relay"
)

// fakeUp is a relay session the test controls.
type fakeUp struct {
	done   chan struct{}
	once   sync.Once
	closed atomic.Bool
}

func newFakeUp() *fakeUp                { return &fakeUp{done: make(chan struct{})} }
func (u *fakeUp) Done() <-chan struct{} { return u.done }
func (u *fakeUp) Err() error            { return errors.New("relay closed") }
func (u *fakeUp) Close() error          { u.closed.Store(true); u.end(); return nil }
func (u *fakeUp) end()                  { u.once.Do(func() { close(u.done) }) }

// fakeRelay implements Config.Negotiate/Dial.
type fakeRelay struct {
	mu           sync.Mutex
	negotiations int
	negErr       error
	negGate      chan struct{} // Negotiate blocks on it (ignoring ctx) when set
	dialGate     chan struct{} // Dial blocks on it when set
	dialStarted  chan struct{}
	endAtOnce    bool // sessions end immediately without video
	ups          []*fakeUp
	onVideo      func([]byte, bool)
	dialed       chan *fakeUp
}

func newFakeRelay() *fakeRelay {
	return &fakeRelay{dialed: make(chan *fakeUp, 16), dialStarted: make(chan struct{}, 16)}
}

func (f *fakeRelay) config() Config {
	return Config{
		Name: "test",
		Negotiate: func(ctx context.Context) (*relay.StreamInfo, error) {
			f.mu.Lock()
			f.negotiations++
			gate, err := f.negGate, f.negErr
			f.mu.Unlock()
			if gate != nil {
				<-gate
			}
			if err != nil {
				return nil, err
			}
			return &relay.StreamInfo{Host: "relay.example"}, nil
		},
		Dial: func(ctx context.Context, _ *relay.StreamInfo, onVideo func([]byte, bool)) (Upstream, error) {
			f.dialStarted <- struct{}{}
			f.mu.Lock()
			gate := f.dialGate
			f.mu.Unlock()
			if gate != nil {
				<-gate
			}
			up := newFakeUp()
			f.mu.Lock()
			f.ups = append(f.ups, up)
			f.onVideo = onVideo
			f.mu.Unlock()
			if f.endAtOnce {
				up.end()
			}
			f.dialed <- up
			return up, nil
		},
		Grace:        50 * time.Millisecond,
		Backoff:      []time.Duration{time.Millisecond},
		MaxFailures:  3,
		ViewerBuffer: 64,
	}
}

func (f *fakeRelay) waitDial(t *testing.T) *fakeUp {
	t.Helper()
	select {
	case up := <-f.dialed:
		return up
	case <-time.After(time.Second):
		t.Fatal("no dial")
		return nil
	}
}

func (f *fakeRelay) push(b []byte, ts bool) {
	f.mu.Lock()
	cb := f.onVideo
	f.mu.Unlock()
	cb(b, ts)
}

func (f *fakeRelay) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.negotiations
}

func recv(t *testing.T, v *Viewer) []byte {
	t.Helper()
	select {
	case b, ok := <-v.C:
		if !ok {
			t.Fatalf("viewer closed: %v", v.Err())
		}
		return b
	case <-time.After(time.Second):
		t.Fatal("no data for viewer")
		return nil
	}
}

func noData(t *testing.T, v *Viewer) {
	t.Helper()
	select {
	case b, ok := <-v.C:
		t.Fatalf("unexpected data (%d bytes, open=%v)", len(b), ok)
	case <-time.After(60 * time.Millisecond):
	}
}

func waitClosed(t *testing.T, v *Viewer) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		select {
		case _, ok := <-v.C:
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("viewer channel not closed")
		}
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// delta returns a distinct non-key access unit of size n (n >= 8).
func delta(tag byte, n int) []byte {
	b := append(mt.H264Delta(), bytes.Repeat([]byte{tag}, n-len(mt.H264Delta()))...)
	b[5] = tag
	return b
}

func key(tag byte) []byte {
	k := mt.H264Keyframe()
	k[len(k)-1] = tag
	return k
}

func TestHub_StartsOnFirstViewer(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	f.waitDial(t)
	f.push(key(1), false)
	if got := recv(t, v); !bytes.Equal(got, key(1)) {
		t.Fatalf("got % x", got)
	}
	if h.Format() != FormatH264 || f.count() != 1 || !h.Running() {
		t.Fatalf("format %v negotiations %d running %v", h.Format(), f.count(), h.Running())
	}
}

func TestHub_TSPath(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	f.waitDial(t)
	in := bytes.Join([][]byte{
		mt.PAT(0x1000), mt.PMT(0x1000, mt.Stream{Type: 0x1B, PID: 0x100}, mt.Stream{Type: 0x90, PID: 0x101}),
		mt.Packet(0x101, false, []byte{1}), mt.Packet(0x100, true, mt.H264Keyframe()),
	}, nil)
	want := media.NewTSFilter().Write(in)
	f.push(in, true)
	if got := recv(t, v); !bytes.Equal(got, want) {
		t.Fatalf("got %d bytes, want %d", len(got), len(want))
	}
	if h.Format() != FormatTS {
		t.Fatalf("format %v", h.Format())
	}
}

func TestHub_LateJoinerGetsGOP(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	h.Subscribe()
	f.waitDial(t)
	f.push(key(1), false)
	f.push(delta(2, 16), false)
	f.push(delta(3, 16), false)
	v2 := h.Subscribe()
	for _, want := range [][]byte{key(1), delta(2, 16), delta(3, 16)} {
		if got := recv(t, v2); !bytes.Equal(got, want) {
			t.Fatalf("late joiner got % x, want % x", got, want)
		}
	}
}

func TestHub_RotationKeepsViewer(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	up1 := f.waitDial(t)
	f.push(key(1), false)
	recv(t, v)
	up1.end() // the relay ends the pull (~60 s rotation)
	f.waitDial(t)
	if f.count() != 2 {
		t.Fatalf("negotiations = %d", f.count())
	}
	f.push(key(2), false)
	if got := recv(t, v); !bytes.Equal(got, key(2)) {
		t.Fatalf("after rotation got % x", got)
	}
}

func TestHub_StopsAfterGrace(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	up := f.waitDial(t)
	f.push(key(1), false)
	recv(t, v)
	v.Close()
	eventually(t, "upstream closed after grace", up.closed.Load)
	if h.Running() {
		t.Fatal("hub still running")
	}
	time.Sleep(50 * time.Millisecond)
	if f.count() != 1 {
		t.Fatalf("negotiated again after stop: %d", f.count())
	}
}

func TestHub_ResubscribeDuringGrace(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	up := f.waitDial(t)
	f.push(key(1), false)
	v.Close()
	v2 := h.Subscribe()
	time.Sleep(120 * time.Millisecond) // > Grace
	if up.closed.Load() || f.count() != 1 {
		t.Fatalf("session restarted: closed=%v negotiations=%d", up.closed.Load(), f.count())
	}
	recv(t, v2) // GOP
	f.push(delta(5, 16), false)
	if got := recv(t, v2); !bytes.Equal(got, delta(5, 16)) {
		t.Fatalf("got % x", got)
	}
}

func TestHub_CloseDuringNegotiation(t *testing.T) {
	f := newFakeRelay()
	f.negGate = make(chan struct{})
	cfg := f.config()
	cfg.Grace = 10 * time.Millisecond
	h := New(cfg)
	defer h.Close()
	v := h.Subscribe()
	eventually(t, "negotiation started", func() bool { return f.count() == 1 })
	v.Close()
	time.Sleep(50 * time.Millisecond)
	close(f.negGate)
	time.Sleep(100 * time.Millisecond)
	f.mu.Lock()
	n := len(f.ups)
	f.mu.Unlock()
	if n != 0 {
		t.Fatalf("dialed %d relay sessions after the viewer left", n)
	}
	if h.Running() {
		t.Fatal("hub still running")
	}
}

func TestHub_CloseDuringDial(t *testing.T) {
	f := newFakeRelay()
	f.dialGate = make(chan struct{})
	cfg := f.config()
	cfg.Grace = 10 * time.Millisecond
	h := New(cfg)
	defer h.Close()
	v := h.Subscribe()
	<-f.dialStarted
	v.Close()
	time.Sleep(50 * time.Millisecond)
	close(f.dialGate)
	up := f.waitDial(t)
	eventually(t, "late upstream closed", up.closed.Load)
}

func TestHub_GivesUpAfterMaxFailures(t *testing.T) {
	f := newFakeRelay()
	f.negErr = errors.New("boom")
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	waitClosed(t, v)
	if err := v.Err(); err == nil || !strings.Contains(err.Error(), "gave up after 3") || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("Err = %v", err)
	}
	if f.count() != 3 || h.Running() {
		t.Fatalf("negotiations %d running %v", f.count(), h.Running())
	}
	h.Subscribe() // a new viewer starts over
	eventually(t, "new attempt", func() bool { return f.count() > 3 })
}

func TestHub_NoDataSessionIsFailure(t *testing.T) {
	f := newFakeRelay()
	f.endAtOnce = true
	cfg := f.config()
	cfg.MaxFailures = 2
	h := New(cfg)
	defer h.Close()
	v := h.Subscribe()
	waitClosed(t, v)
	if err := v.Err(); err == nil || !strings.Contains(err.Error(), "gave up") {
		t.Fatalf("Err = %v", err)
	}
}

func TestHub_SlowViewerSkipsToKeyframe(t *testing.T) {
	f := newFakeRelay()
	cfg := f.config()
	cfg.ViewerBuffer = 2
	h := New(cfg)
	defer h.Close()
	slow := h.Subscribe()
	fast := h.Subscribe()
	var mu sync.Mutex
	var fastGot [][]byte
	go func() {
		for b := range fast.C {
			mu.Lock()
			fastGot = append(fastGot, b)
			mu.Unlock()
		}
	}()
	f.waitDial(t)
	pushed := [][]byte{key(1), delta(2, 16), delta(3, 16), delta(4, 16)}
	for _, b := range pushed {
		f.push(b, false)
		time.Sleep(10 * time.Millisecond)
	}
	if got := recv(t, slow); !bytes.Equal(got, key(1)) {
		t.Fatalf("slow[0] = % x", got)
	}
	if got := recv(t, slow); !bytes.Equal(got, delta(2, 16)) {
		t.Fatalf("slow[1] = % x", got)
	}
	f.push(delta(5, 16), false) // slow viewer is waiting for a keyframe
	time.Sleep(10 * time.Millisecond)
	f.push(key(6), false)
	time.Sleep(10 * time.Millisecond)
	if got := recv(t, slow); !bytes.Equal(got, key(6)) {
		t.Fatalf("slow viewer resumed with % x, want the next keyframe", got)
	}
	pushed = append(pushed, delta(5, 16), key(6))
	eventually(t, "fast viewer got everything", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return len(fastGot) == len(pushed)
	})
}

func TestHub_GOPCap(t *testing.T) {
	f := newFakeRelay()
	cfg := f.config()
	cfg.MaxGOPBytes = 1000
	h := New(cfg)
	defer h.Close()
	h.Subscribe()
	f.waitDial(t)
	f.push(key(1), false)
	for i := 0; i < 10; i++ {
		f.push(delta(byte(10+i), 200), false)
	}
	late := h.Subscribe()
	noData(t, late)
	f.push(key(2), false)
	if got := recv(t, late); !bytes.Equal(got, key(2)) {
		t.Fatalf("late joiner got % x", got)
	}
}

type permanentErr struct{}

func (permanentErr) Error() string   { return "device offline" }
func (permanentErr) Permanent() bool { return true }

// errUp is an upstream that ends at once with err and no video.
type errUp struct {
	done chan struct{}
	err  error
}

func (u *errUp) Done() <-chan struct{} { return u.done }
func (u *errUp) Err() error            { return u.err }
func (u *errUp) Close() error          { return nil }

func TestHub_PermanentErrorGivesUpAtOnce(t *testing.T) {
	for name, dial := range map[string]func(context.Context, *relay.StreamInfo, func([]byte, bool)) (Upstream, error){
		"dial error": func(context.Context, *relay.StreamInfo, func([]byte, bool)) (Upstream, error) {
			return nil, permanentErr{}
		},
		"session ends with it": func(context.Context, *relay.StreamInfo, func([]byte, bool)) (Upstream, error) {
			u := &errUp{done: make(chan struct{}), err: permanentErr{}}
			close(u.done)
			return u, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFakeRelay()
			cfg := f.config()
			cfg.MaxFailures = 6
			cfg.Dial = dial
			h := New(cfg)
			defer h.Close()
			v := h.Subscribe()
			waitClosed(t, v)
			if err := v.Err(); err == nil || !strings.Contains(err.Error(), "device offline") {
				t.Fatalf("Err = %v", err)
			}
			if f.count() != 1 {
				t.Fatalf("negotiated %d times, want 1 (no retries)", f.count())
			}
		})
	}
}

func TestHub_RawChunkInTSSessionStaysTS(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	f.waitDial(t)
	tables := bytes.Join([][]byte{mt.PAT(0x1000), mt.PMT(0x1000, mt.Stream{Type: 0x1B, PID: 0x100}, mt.Stream{Type: 0x91, PID: 0x101})}, nil)
	f.push(append(tables, mt.Packet(0x100, true, mt.H264Keyframe())...), true)
	recv(t, v)
	// A part the relay sent without a content type arrives flagged as raw.
	video := mt.Packet(0x100, false, []byte{1, 2, 3})
	f.push(append(mt.Packet(0x101, false, []byte{9}), video...), false)
	if got := recv(t, v); !bytes.Equal(got, video) {
		t.Fatalf("got % x…, want only the video packet", got[:8])
	}
	if h.Format() != FormatTS {
		t.Fatalf("format flipped to %v", h.Format())
	}
}

func TestViewer_CloseNowStopsAtOnce(t *testing.T) {
	f := newFakeRelay()
	cfg := f.config()
	cfg.Grace = 10 * time.Second
	h := New(cfg)
	defer h.Close()
	a, b := h.Subscribe(), h.Subscribe()
	up := f.waitDial(t)
	a.CloseNow()
	if !h.Running() {
		t.Fatal("stopped while another viewer still watches")
	}
	b.CloseNow()
	if h.Running() {
		t.Fatal("still running after the last viewer closed now (grace skipped)")
	}
	eventually(t, "upstream closed", up.closed.Load)
}

func TestHub_NoRestartAfterClose(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	h.Close()
	v := h.Subscribe()
	select {
	case _, ok := <-v.C:
		if ok {
			t.Fatal("a viewer got data from a closed hub")
		}
	case <-time.After(time.Second):
		t.Fatal("a viewer of a closed hub was left open")
	}
	time.Sleep(50 * time.Millisecond)
	if !errors.Is(v.Err(), ErrClosed) || h.Running() || f.count() != 0 {
		t.Fatalf("err %v running %v negotiations %d: a closed hub restarted", v.Err(), h.Running(), f.count())
	}
}

func TestHub_PerRunState(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	v := h.Subscribe()
	f.waitDial(t)
	f.mu.Lock()
	old := f.onVideo // run 1's callback
	f.mu.Unlock()
	v.CloseNow()
	v2 := h.Subscribe() // run 2
	f.waitDial(t)
	old(key(9), false) // run 1's late bytes
	f.push(key(2), false)
	if got := recv(t, v2); !bytes.Equal(got, key(2)) {
		t.Fatalf("run 1's late bytes reached run 2: % x", got)
	}
}

func TestManager_NoLiveHubsAfterClose(t *testing.T) {
	f := newFakeRelay()
	m := NewManager(func(tapo.Device) *Hub { return New(f.config()) })
	m.Close()
	v := m.Hub(tapo.Device{DeviceID: "D1"}).Subscribe()
	select {
	case _, ok := <-v.C:
		if ok {
			t.Fatal("got data from a closed manager's hub")
		}
	case <-time.After(time.Second):
		t.Fatal("a closed manager handed out a live hub")
	}
	time.Sleep(50 * time.Millisecond)
	if f.count() != 0 {
		t.Fatalf("%d negotiations after the manager closed", f.count())
	}
}

func tsWithAudio(tag byte) []byte {
	pmt := mt.PMT(0x1000, mt.Stream{Type: 0x1B, PID: 0x44}, mt.Stream{Type: 0x91, PID: 0x45})
	vid := mt.PESPackets(0x44, 0xE0, append(mt.H264Keyframe(), tag))
	aud := mt.PESPackets(0x45, 0xC0, bytes.Repeat([]byte{0x70 + tag%8}, 320))
	return bytes.Join([][]byte{mt.PAT(0x1000), pmt, vid, aud}, nil)
}

func TestHub_AudioSubscriber(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	a := h.SubscribeAudio()
	f.waitDial(t)
	f.push(tsWithAudio(1), true)
	select {
	case c := <-a.C:
		if c.Rate != 16000 || len(c.Data) != 320 {
			t.Fatalf("chunk rate %d len %d", c.Rate, len(c.Data))
		}
	case <-time.After(time.Second):
		t.Fatal("no audio")
	}
	a.Close()
}

func TestHub_AudioDoesNotChangeVideo(t *testing.T) {
	collect := func(withAudio bool) []byte {
		f := newFakeRelay()
		h := New(f.config())
		defer h.Close()
		v := h.Subscribe()
		if withAudio {
			defer h.SubscribeAudio().Close()
		}
		f.waitDial(t)
		var got []byte
		for i := byte(1); i <= 3; i++ {
			f.push(tsWithAudio(i), true)
			got = append(got, recv(t, v)...)
		}
		return got
	}
	if a, b := collect(false), collect(true); !bytes.Equal(a, b) {
		t.Fatal("an audio listener changed what video viewers get")
	}
}

func TestHub_AudioViewerKeepsStream(t *testing.T) {
	f := newFakeRelay()
	h := New(f.config())
	defer h.Close()
	a := h.SubscribeAudio()
	up := f.waitDial(t)
	time.Sleep(120 * time.Millisecond) // > grace
	if !h.Running() || up.closed.Load() {
		t.Fatal("a listener alone didn't keep the stream")
	}
	a.Close()
	eventually(t, "stopped after the listener left", func() bool { return !h.Running() })
}
