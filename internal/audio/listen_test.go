package audio

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/hub"
	mt "github.com/armen181/Tapo/internal/media/mediatest"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

type fakeOut struct {
	mu     sync.Mutex
	s      *Stream
	stops  int
	volume float64
}

func (o *fakeOut) Play(s *Stream) error { o.mu.Lock(); o.s = s; o.mu.Unlock(); return nil }
func (o *fakeOut) Stop()                { o.mu.Lock(); o.stops++; o.s = nil; o.mu.Unlock() }
func (o *fakeOut) SetVolume(v float64)  { o.mu.Lock(); o.volume = v; o.mu.Unlock() }

type up struct{ done chan struct{} }

func (u *up) Done() <-chan struct{} { return u.done }
func (u *up) Err() error            { return nil }
func (u *up) Close() error {
	select {
	case <-u.done:
	default:
		close(u.done)
	}
	return nil
}

func audioHub(t *testing.T) *hub.Hub { return audioHubGrace(t, 50*time.Millisecond) }

func audioHubGrace(t *testing.T, grace time.Duration) *hub.Hub {
	ts := bytes.Join([][]byte{mt.PAT(0x1000), mt.PMT(0x1000, mt.Stream{Type: 0x1B, PID: 0x44}, mt.Stream{Type: 0x91, PID: 0x45}),
		mt.PESPackets(0x45, 0xC0, bytes.Repeat([]byte{0x80}, 320))}, nil)
	h := hub.New(hub.Config{
		Name:      "test",
		Negotiate: func(context.Context) (*relay.StreamInfo, error) { return &relay.StreamInfo{}, nil },
		Dial: func(ctx context.Context, _ *relay.StreamInfo, onVideo func([]byte, bool)) (hub.Upstream, error) {
			u := &up{done: make(chan struct{})}
			go func() {
				tk := time.NewTicker(20 * time.Millisecond)
				defer tk.Stop()
				for {
					select {
					case <-u.done:
						return
					case <-tk.C:
						onVideo(ts, true)
					}
				}
			}()
			return u, nil
		},
		Grace: grace,
	})
	t.Cleanup(h.Close)
	return h
}

func TestListener_StartStop(t *testing.T) {
	h := audioHub(t)
	out := &fakeOut{}
	l := NewListener(func(tapo.Device, relay.Quality) *hub.Hub { return h }, out)
	if err := l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for {
		out.mu.Lock()
		s := out.s
		out.mu.Unlock()
		if s != nil && s.Buffered() > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no audio reached the player")
		}
		time.Sleep(10 * time.Millisecond)
	}
	l.Stop()
	if out.stops == 0 || l.Active() {
		t.Fatalf("stops %d active %v", out.stops, l.Active())
	}
	time.Sleep(150 * time.Millisecond) // > grace: the stream stops without a listener
	if h.Running() {
		t.Fatal("the stream kept running after Stop")
	}
}

func TestListener_NoHub(t *testing.T) {
	l := NewListener(func(tapo.Device, relay.Quality) *hub.Hub { return nil }, &fakeOut{})
	if err := l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD); err == nil {
		t.Fatal("started without a stream")
	}
}

func TestListener_StopIsImmediate(t *testing.T) {
	h := audioHubGrace(t, 10*time.Second)
	l := NewListener(func(tapo.Device, relay.Quality) *hub.Hub { return h }, &fakeOut{})
	if err := l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	l.Stop()
	if h.Running() {
		t.Fatal("the stream waits out its grace after the listener stopped (the old stream competes with the next)")
	}
}

func TestListener_InactiveWhenStreamEnds(t *testing.T) {
	h := audioHub(t)
	l := NewListener(func(tapo.Device, relay.Quality) *hub.Hub { return h }, &fakeOut{})
	_ = l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD)
	h.Close() // the stream gave up
	deadline := time.Now().Add(time.Second)
	for l.Active() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if l.Active() {
		t.Fatal("still active after the stream ended")
	}
}

func TestStream_CloseEndsReading(t *testing.T) {
	s := NewStream()
	s.Close()
	if _, err := s.Read(make([]byte, 64)); err != io.EOF {
		t.Fatalf("Read after Close: %v, want io.EOF (the mixer drops the stream)", err)
	}
}
