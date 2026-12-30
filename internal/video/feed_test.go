package video

import (
	"cmp"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

// testUp is a relay session fed from testdata/sample.ts.
type testUp struct {
	done chan struct{}
	once sync.Once
}

func (u *testUp) Done() <-chan struct{} { return u.done }
func (u *testUp) Err() error            { return errors.New("relay closed") }
func (u *testUp) Close() error          { u.end(); return nil }
func (u *testUp) end()                  { u.once.Do(func() { close(u.done) }) }

// testRelay drives a hub: "loop" streams the sample forever in real time,
// "once" ends each relay session after one pass (a rotation), "stall" goes
// silent for 5 s after the first pass, "offline" fails every negotiation.
type testRelay struct {
	mode         string
	grace        time.Duration // hub grace (default 50 ms)
	stalled      atomic.Bool
	dials        atomic.Int32
	negotiations atomic.Int32
}

func (r *testRelay) hub(t *testing.T) *hub.Hub {
	ts := sample(t)
	maxFailures := 3
	if r.mode == "offline" {
		maxFailures = 1
	}
	h := hub.New(hub.Config{
		Name: "test",
		Negotiate: func(context.Context) (*relay.StreamInfo, error) {
			r.negotiations.Add(1)
			if r.mode == "offline" {
				return nil, errors.New("device offline")
			}
			return &relay.StreamInfo{Host: "relay.example"}, nil
		},
		Dial: func(_ context.Context, _ *relay.StreamInfo, onVideo func([]byte, bool)) (hub.Upstream, error) {
			r.dials.Add(1)
			up := &testUp{done: make(chan struct{})}
			go func() {
				const chunk = 7 * 188
				interval := 4 * time.Second * chunk / time.Duration(len(ts))
				for {
					for i := 0; i < len(ts); i += chunk {
						select {
						case <-up.done:
							return
						case <-time.After(interval):
						}
						onVideo(ts[i:min(i+chunk, len(ts))], true)
					}
					if r.mode == "once" {
						up.end()
						return
					}
					if r.mode == "stall" && !r.stalled.Swap(true) {
						select { // connection stays open, but no data for 5 s
						case <-up.done:
							return
						case <-time.After(5 * time.Second):
						}
					}
				}
			}()
			return up, nil
		},
		Grace:       cmp.Or(r.grace, 50*time.Millisecond),
		Backoff:     []time.Duration{10 * time.Millisecond},
		MaxFailures: maxFailures,
	})
	t.Cleanup(h.Close)
	return h
}

func newTestFeed(t *testing.T, h *hub.Hub, mod func(*FeedConfig)) (*Feed, *atomic.Int32) {
	t.Helper()
	ffmpeg := ffmpegOrSkip(t)
	var invalidations atomic.Int32
	cfg := FeedConfig{
		Hub:        func() *hub.Hub { return h },
		FFmpeg:     func() string { return ffmpeg },
		Invalidate: func() { invalidations.Add(1) },
		IdleStop:   100 * time.Millisecond,
		Backoff:    []time.Duration{50 * time.Millisecond},
		ThumbPath:  filepath.Join(t.TempDir(), "thumb.jpg"),
	}
	if mod != nil {
		mod(&cfg)
	}
	f := NewFeed(cfg)
	t.Cleanup(f.Close)
	return f, &invalidations
}

func eventually(t *testing.T, d time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func playing(f *Feed) func() bool { return func() bool { return f.Status().State == Playing } }

func TestFeed_Plays(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, inv := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	if img := f.Frame(); img == nil || img.Bounds().Dx() != 160 || img.Bounds().Dy() != 120 {
		t.Fatalf("frame = %v", img)
	}
	if inv.Load() == 0 {
		t.Fatal("Invalidate never called")
	}
}

func TestFeed_SharedSubscription(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	if n := r.dials.Load(); n != 1 {
		t.Fatalf("dials = %d, want 1", n)
	}
}

func TestFeed_StopsAfterRelease(t *testing.T) {
	r := &testRelay{mode: "loop"}
	h := r.hub(t)
	f, _ := newTestFeed(t, h, nil)
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	d := f.testDecoder()
	f.Release()
	eventually(t, time.Second, "decoder exit", d.Exited)
	eventually(t, time.Second, "hub stop", func() bool { return !h.Running() })
}

func TestFeed_ReacquireDuringIdleKeepsStream(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), func(c *FeedConfig) { c.IdleStop = 300 * time.Millisecond })
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	d := f.testDecoder()
	f.Release()
	time.Sleep(100 * time.Millisecond)
	f.Acquire()
	time.Sleep(500 * time.Millisecond)
	if r.dials.Load() != 1 || f.testDecoder() != d || d.Exited() {
		t.Fatalf("stream restarted: dials %d, same decoder %v", r.dials.Load(), f.testDecoder() == d)
	}
}

func TestFeed_FailedRetries(t *testing.T) {
	r := &testRelay{mode: "offline"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 3*time.Second, "failed state", func() bool { return f.Status().State == Failed })
	st := f.Status()
	if st.Err == nil || !strings.Contains(st.Err.Error(), "device offline") || st.RetryAt.IsZero() {
		t.Fatalf("status %+v", st)
	}
	n := r.negotiations.Load()
	eventually(t, 3*time.Second, "retries", func() bool { return r.negotiations.Load() >= n+2 })
}

func TestFeed_ResumesAfterUpstreamEnds(t *testing.T) {
	r := &testRelay{mode: "once"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	eventually(t, 8*time.Second, "second relay session", func() bool { return r.dials.Load() >= 2 })
	before := f.Frame()
	eventually(t, 5*time.Second, "new frames after the rotation", func() bool {
		return f.Status().State == Playing && f.Frame() != before
	})
}

func TestFeed_DecoderCrashRestarts(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	d := f.testDecoder()
	_ = d.cmd.Process.Kill()
	eventually(t, 8*time.Second, "a new decoder playing", func() bool {
		return f.testDecoder() != d && f.Status().State == Playing
	})
}

func TestFeed_ThumbnailPersists(t *testing.T) {
	r := &testRelay{mode: "loop"}
	path := filepath.Join(t.TempDir(), "thumbs", "D1.jpg")
	f, _ := newTestFeed(t, r.hub(t), func(c *FeedConfig) { c.ThumbPath = path })
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	f.Release()
	eventually(t, 2*time.Second, "thumbnail file", func() bool { _, err := os.Stat(path); return err == nil })
	g, _ := newTestFeed(t, nil, func(c *FeedConfig) { c.ThumbPath = path })
	eventually(t, 2*time.Second, "thumbnail from disk", func() bool { return g.Thumbnail() != nil })
	if img := g.Thumbnail(); img.Bounds().Dx() != 160 {
		t.Fatalf("thumbnail from disk = %v", img.Bounds())
	}
}

func TestFeed_CloseKillsFFmpeg(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	d := f.testDecoder()
	f.Close()
	eventually(t, 2*time.Second, "ffmpeg exit", d.Exited)
}

func TestFeed_OfflineStartsNoDecoder(t *testing.T) {
	r := &testRelay{mode: "offline"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 3*time.Second, "failed state", func() bool { return f.Status().State == Failed })
	n := r.negotiations.Load()
	eventually(t, 3*time.Second, "a retry", func() bool { return r.negotiations.Load() > n })
	if d := f.testDecoder(); d != nil {
		t.Fatal("an FFmpeg process was started for a camera that never sent video")
	}
}

func TestFeed_StallShowsConnecting(t *testing.T) {
	r := &testRelay{mode: "stall"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	eventually(t, 8*time.Second, "connecting during the stall", func() bool { return f.Status().State == Connecting })
	if f.Frame() == nil {
		t.Fatal("the last picture should stay (dimmed) while reconnecting")
	}
	eventually(t, 8*time.Second, "playing again after the stall", playing(f))
}

type hubsByQuality map[relay.Quality]*hub.Hub

func (h hubsByQuality) HubAt(_ tapo.Device, q relay.Quality) *hub.Hub { return h[q] }

func TestFeeds_PerQuality(t *testing.T) {
	fs := NewFeeds(hubsByQuality{}, "ffmpeg", t.TempDir())
	defer fs.Close()
	d := tapo.Device{DeviceID: "D1"}
	hd, sd := fs.Get(d, relay.QualityHD), fs.Get(d, relay.QualitySD)
	if hd == sd || fs.Get(d, relay.QualityHD) != hd {
		t.Fatalf("HD %p SD %p", hd, sd)
	}
}

func TestFeed_AvailabilityOnline(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	if a, _ := f.Availability(); a != Unknown {
		t.Fatalf("before playing: %v", a)
	}
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	if a, at := f.Availability(); a != Online || at.IsZero() {
		t.Fatalf("availability %v at %v", a, at)
	}
}

type permanentErr struct{}

func (permanentErr) Error() string   { return "device offline" }
func (permanentErr) Permanent() bool { return true }

func TestFeed_AvailabilityOffline(t *testing.T) {
	h := hub.New(hub.Config{
		Name:      "offline",
		Negotiate: func(context.Context) (*relay.StreamInfo, error) { return &relay.StreamInfo{}, nil },
		Dial: func(context.Context, *relay.StreamInfo, func([]byte, bool)) (hub.Upstream, error) {
			return nil, permanentErr{}
		},
		Grace: 50 * time.Millisecond,
	})
	t.Cleanup(h.Close)
	f, _ := newTestFeed(t, h, nil)
	f.Acquire()
	eventually(t, 3*time.Second, "offline", func() bool { a, _ := f.Availability(); return a == Offline })
}

func TestFeed_ThumbTimeFromDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "D1.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 32, 18))
	file, _ := os.Create(path)
	_ = jpeg.Encode(file, img, nil)
	file.Close()
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.Local)
	if err := os.Chtimes(path, at, at); err != nil {
		t.Fatal(err)
	}
	f, _ := newTestFeed(t, nil, func(c *FeedConfig) { c.ThumbPath = path })
	if got := f.ThumbTime(); !got.Equal(at) {
		t.Fatalf("ThumbTime = %v, want %v", got, at)
	}
	eventually(t, 2*time.Second, "picture loaded", func() bool { return f.Thumbnail() != nil })
}

func TestFeeds_ShareThumbnailAcrossQualities(t *testing.T) {
	r := &testRelay{mode: "loop"}
	h := r.hub(t)
	fs := NewFeeds(hubsByQuality{relay.QualityHD: h, relay.QualitySD: h}, ffmpegOrSkip(t), t.TempDir())
	defer fs.Close()
	d := tapo.Device{DeviceID: "D1"}
	hd, sd := fs.Get(d, relay.QualityHD), fs.Get(d, relay.QualitySD)
	hd.Acquire()
	eventually(t, 5*time.Second, "HD playing", playing(hd))
	if sd.Thumbnail() == nil || sd.ThumbTime().IsZero() {
		t.Fatal("the SD feed doesn't see the picture the HD feed just showed")
	}
}

func TestFeed_IdleAfterStop(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	if st := f.Status().State; st != Idle {
		t.Fatalf("never started: state %v, want Idle", st)
	}
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	f.Release()
	eventually(t, 3*time.Second, "idle after the stream stopped", func() bool { return f.Status().State == Idle })
}

func TestFeed_ReleaseNowStopsAtOnce(t *testing.T) {
	r := &testRelay{mode: "loop", grace: 10 * time.Second}
	h := r.hub(t)
	f, _ := newTestFeed(t, h, func(c *FeedConfig) { c.IdleStop = 10 * time.Second })
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	f.ReleaseNow()
	eventually(t, 2*time.Second, "relay stopped without waiting for idle stop and grace", func() bool { return !h.Running() })
	eventually(t, 2*time.Second, "idle", func() bool { return f.Status().State == Idle })
}

func tapoDevice(id string) tapo.Device { return tapo.Device{DeviceID: id} }

func TestFeeds_OfflineSharedAcrossQualities(t *testing.T) {
	off := hub.New(hub.Config{
		Name:      "offline",
		Negotiate: func(context.Context) (*relay.StreamInfo, error) { return &relay.StreamInfo{}, nil },
		Dial: func(context.Context, *relay.StreamInfo, func([]byte, bool)) (hub.Upstream, error) {
			return nil, permanentErr{}
		},
		Grace: 50 * time.Millisecond,
	})
	t.Cleanup(off.Close)
	fs := NewFeeds(hubsByQuality{relay.QualityHD: off}, "ffmpeg", t.TempDir())
	defer fs.Close()
	d := tapoDevice("D1")
	fs.Get(d, relay.QualityHD).Acquire()
	eventually(t, 3*time.Second, "the SD feed (cards) learns the camera is offline", func() bool {
		a, _ := fs.Get(d, relay.QualitySD).Availability()
		return a == Offline
	})
}

func TestFeed_RestartKeepsNewStatus(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.Acquire()
	f.mu.Lock()
	old := f.runDone
	f.mu.Unlock()
	f.ReleaseNow()
	f.Acquire() // a new run starts before the old one noticed
	f.setStatusFor(old, Status{State: Failed, Err: errors.New("late")})
	if st := f.Status(); st.State == Failed {
		t.Fatalf("the old run overwrote the new run's status: %+v", st)
	}
}

func TestFeed_DecoderCrashMessage(t *testing.T) {
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), func(c *FeedConfig) {
		c.Backoff = []time.Duration{10 * time.Second} // stay Failed while we look
	})
	f.Acquire()
	eventually(t, 5*time.Second, "playing", playing(f))
	_ = f.testDecoder().cmd.Process.Kill() // FFmpeg dies mid-stream
	eventually(t, 5*time.Second, "failed", func() bool { return f.Status().State == Failed })
	if err := f.Status().Err; err == nil || !strings.Contains(err.Error(), "decoder") {
		t.Fatalf("error %v, want it to name the video decoder", err)
	}
}

// FFmpeg that stops reading but hasn't exited yet: the feed's writer fails
// first, and the error must still name the decoder (it once said "the
// camera stream ended", about 1 run in 50 with a real crash).
func TestFeed_DecoderClosesInput(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script as FFmpeg")
	}
	dead := filepath.Join(t.TempDir(), "ffmpeg")
	_ = os.WriteFile(dead, []byte("#!/bin/sh\nexec 0<&-\nsleep 2\necho 'decoder blew up' >&2\nexit 1\n"), 0o755)
	r := &testRelay{mode: "loop"}
	f, _ := newTestFeed(t, r.hub(t), func(c *FeedConfig) {
		c.FFmpeg = func() string { return dead }
		c.Backoff = []time.Duration{10 * time.Second}
	})
	f.Acquire()
	eventually(t, 6*time.Second, "failed", func() bool { return f.Status().State == Failed })
	if err := f.Status().Err; err == nil || !strings.Contains(err.Error(), "decoder") {
		t.Fatalf("error %v, want it to name the video decoder", err)
	}
}

// Try now (stage 7c): a failed feed waiting out its backoff starts its next
// session at once.
func TestFeed_RetryNowStartsAtOnce(t *testing.T) {
	r := &testRelay{mode: "offline"}
	f, _ := newTestFeed(t, r.hub(t), func(c *FeedConfig) {
		c.Backoff = []time.Duration{10 * time.Second}
	})
	f.Acquire()
	eventually(t, 3*time.Second, "failed state", func() bool { return f.Status().State == Failed })
	n := r.negotiations.Load()
	f.RetryNow()
	eventually(t, 2*time.Second, "a new session", func() bool { return r.negotiations.Load() > n })
}

func TestFeed_RetryNowIdleIsNoOp(t *testing.T) {
	r := &testRelay{mode: "offline"}
	f, _ := newTestFeed(t, r.hub(t), nil)
	f.RetryNow() // not acquired: nothing starts
	time.Sleep(100 * time.Millisecond)
	if st := f.Status(); st.State != Idle {
		t.Fatalf("status %v after RetryNow on an idle feed", st.State)
	}
}

// Some cameras send raw H.264 instead of MPEG-TS: the picture must show too.
func TestFeed_RawH264(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	raw, err := exec.Command(ffmpeg, "-hide_banner", "-loglevel", "error", "-i", "testdata/sample.ts", "-an", "-c:v", "copy", "-f", "h264", "pipe:1").Output()
	if err != nil || len(raw) == 0 {
		t.Fatalf("extracting H.264: %v (%d bytes)", err, len(raw))
	}
	h := hub.New(hub.Config{
		Name:      "raw",
		Negotiate: func(context.Context) (*relay.StreamInfo, error) { return &relay.StreamInfo{}, nil },
		Dial: func(_ context.Context, _ *relay.StreamInfo, onVideo func([]byte, bool)) (hub.Upstream, error) {
			up := &testUp{done: make(chan struct{})}
			go func() {
				const chunk = 1000
				interval := 4 * time.Second * chunk / time.Duration(len(raw))
				for {
					for i := 0; i < len(raw); i += chunk {
						select {
						case <-up.done:
							return
						case <-time.After(interval):
						}
						onVideo(raw[i:min(i+chunk, len(raw))], false)
					}
				}
			}()
			return up, nil
		},
		Grace: 50 * time.Millisecond, Backoff: []time.Duration{10 * time.Millisecond}, MaxFailures: 3,
	})
	t.Cleanup(h.Close)
	f, _ := newTestFeed(t, h, nil)
	f.Acquire()
	eventually(t, 8*time.Second, "a picture from raw H.264", func() bool { return playing(f)() && f.Frame() != nil })
	if c := f.Frame().RGBAAt(20, 10); c.R < 230 || c.G > 40 || c.B > 40 {
		t.Fatalf("pixel (20,10) = %v, want red", c)
	}
	f.Release()
}
