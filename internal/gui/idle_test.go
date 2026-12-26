package gui

import (
	"fmt"
	"image"
	"testing"
	"time"

	"gioui.org/f32"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// settledWakeup lays out a screen until its animations settle, then
// reports how soon it still asks to be drawn again.
func settledWakeup(u *UI, x *routed, w, h int) (time.Duration, bool) {
	for i := 0; i < 160; i++ { // 8 s: the grid's staggered starts are over
		x.advance(50 * time.Millisecond)
		x.frame(u, w, h)
		x.r.WakeupTime() // the router keeps a request until it is read
	}
	x.advance(50 * time.Millisecond)
	x.frame(u, w, h)
	at, ok := x.r.WakeupTime()
	return at.Sub(x.now), ok
}

func TestIdle_NoFramesWhenSettled(t *testing.T) {
	cases := []struct {
		name string
		show func(u *UI, a *fakeAccount, feeds *fakeFeeds)
	}{
		{"live", func(u *UI, a *fakeAccount, feeds *fakeFeeds) {
			for _, d := range a.cams {
				f := feeds.feed(d.DeviceID)
				f.thumb, f.thumbAt = solidPicture(320, 180, colorRGBA(90, 120, 160)), time.Now()
			}
			u.ShowCameras()
		}},
		{"events", func(u *UI, a *fakeAccount, feeds *fakeFeeds) { u.ShowEvents() }},
		{"grid", func(u *UI, a *fakeAccount, feeds *fakeFeeds) {
			for _, d := range a.cams {
				f := feeds.feed(d.DeviceID)
				f.frame, f.status = solidPicture(640, 360, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
			}
			u.ShowGrid()
		}},
		{"preferences", func(u *UI, a *fakeAccount, feeds *fakeFeeds) { u.openPrefs(prefsAppearance) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u, a, feeds := signedInUI(t, 4)
			u.d.Settings.ReduceMotion = false
			var x routed
			liveClock(u, &x)
			c.show(u, a, feeds)
			u.Drain()
			if d, ok := settledWakeup(u, &x, 1280, 800); ok && d < time.Second {
				t.Fatalf("settled %s still asks for a frame in %v", c.name, d)
			}
		})
	}
}

func TestIdle_LoopsArePaced(t *testing.T) {
	u, a, feeds := signedInUI(t, 2)
	u.d.Settings.ReduceMotion = false
	var x routed
	liveClock(u, &x)
	_ = a
	_ = feeds // no pictures yet: the tiles shimmer
	if d, ok := settledWakeup(u, &x, 1280, 800); !ok || d < 60*time.Millisecond {
		t.Fatalf("a shimmering tile asks for the next frame in %v (ok %v), want ≥ 60 ms", d, ok)
	}
}

// TestMatrix_LargeTextSmallWindows: at 150 % text on small windows the
// Live toolbar's controls stay inside the window and don't overlap.
func TestMatrix_LargeTextSmallWindows(t *testing.T) {
	for _, w := range []int{360, 400, 480, 600} {
		for _, look := range []string{"dark", "light"} {
			t.Run(fmt.Sprintf("%d-%s", w, look), func(t *testing.T) {
				restoreColours(t)
				u, a, _ := eventsUI(t, 6)
				u.d.Settings.TextScale = 1.5
				u.d.Settings.Appearance = look
				for _, sc := range []struct {
					show   func()
					labels []string
				}{
					{u.ShowCameras, []string{"Show the sidebar", "Search cameras", "Cameras", "Grid", "Refresh cameras"}},
					{u.ShowGrid, []string{"Show the sidebar", "Cameras", "Grid"}},
					{u.ShowEvents, []string{"Show the sidebar", "All cameras", "All", "Person", "Motion"}},
					{func() { u.OpenCamera(a.cams[0].DeviceID) }, []string{"Back", "HD", "SD", "Snapshot (S)", "Fullscreen (F)"}},
				} {
					sc.show()
					u.Drain()
					u.pointerMoved()
					var x routed
					x.frame(u, w, 760)
					x.frame(u, w, 760)
					var rs []image.Rectangle
					for _, l := range sc.labels {
						b, ok := boundsOf(&x, l)
						if !ok {
							t.Fatalf("%v: no %q", u.Screen(), l)
						}
						if !b.In(image.Rect(0, 0, w, 760)) {
							t.Errorf("%v: %q at %v, outside the window", u.Screen(), l, b)
						}
						for _, o := range rs {
							if b.Overlaps(o) {
								t.Errorf("%v: %q at %v overlaps %v", u.Screen(), l, b, o)
							}
						}
						rs = append(rs, b)
					}
				}
			})
		}
	}
}

// Stage 7c: every new animation settles, and then nothing asks for a frame
// sooner than its own long timers.
func TestIdle_NewAnimationsSettle(t *testing.T) {
	type tc struct {
		name string
		run  func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed)
		min  time.Duration // the soonest a settled screen may still ask (a timer, not an animation)
	}
	cases := []tc{
		{"scrollbar", func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed) {
			u.ShowEvents()
			u.Drain()
			x.frame(u, 1280, 800)
			wheel(x, f32.Pt(400, 400), 120)
			x.frame(u, 1280, 800)
		}, time.Second},
		{"snapshot card", func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed) {
			f := feeds.feed(a.cams[0].DeviceID)
			f.frame, f.status = solidPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
			u.OpenCamera(a.cams[0].DeviceID)
			x.frame(u, 1280, 800)
			u.snapshot()
			u.Drain()
			x.frame(u, 1280, 800)
		}, time.Second},
		{"zoom locator", func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed) {
			f := feeds.feed(a.cams[0].DeviceID)
			f.frame, f.status = solidPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
			u.OpenCamera(a.cams[0].DeviceID)
			x.frame(u, 1280, 800)
			u.zoomBy(2, u.zoomCentre())
			x.frame(u, 1280, 800)
		}, time.Second},
		{"clip transport", func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed) {
			u.d.NewClip = func(tapo.Event) Clip { return &fakeClip{dur: 16 * time.Second} }
			u.d.Events = func() Events { return &fakeEvents{events: someEvents(4)} }
			u.ShowEvents()
			u.Drain()
			x.frame(u, 800, 700)
			u.OpenEvent(u.evs.shown[0])
		}, 200 * time.Millisecond}, // a playing clip's time ticks every 250 ms
		{"badge pop", func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed) {
			u.newEvents = 2
			x.frame(u, 1280, 800)
			u.newEvents = 5
			x.frame(u, 1280, 800)
		}, time.Second},
		{"refresh spin", func(t *testing.T, u *UI, a *fakeAccount, feeds *fakeFeeds, x *routed) {
			for _, d := range a.cams {
				f := feeds.feed(d.DeviceID)
				f.thumb, f.thumbAt = solidPicture(320, 180, colorRGBA(90, 120, 160)), time.Now()
			}
			u.refreshNow()
			u.Drain()
			x.frame(u, 1280, 800)
		}, time.Second},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u, a, feeds := signedInUI(t, 4)
			u.d.Settings.ReduceMotion = false
			x := &routed{}
			liveClock(u, x)
			x.frame(u, 1280, 800)
			c.run(t, u, a, feeds, x)
			w, h := 1280, 800
			if c.name == "clip transport" {
				w, h = 800, 700
			}
			if d, ok := settledWakeup(u, x, w, h); ok && d < c.min {
				t.Fatalf("settled after the %s, a frame is still due in %v", c.name, d)
			}
		})
	}
}
