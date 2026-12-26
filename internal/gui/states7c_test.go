package gui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/armen181/Tapo/internal/video"
)

// cameraWith opens the first camera with its feed set up by set.
func cameraWith(t *testing.T, set func(f *fakeFeed)) (*UI, *fakeFeed, *routed) {
	t.Helper()
	u, a, feeds := signedInUI(t, 4)
	u.recordTexts = true
	f := feeds.feed(a.cams[0].DeviceID)
	set(f)
	u.OpenCamera(a.cams[0].DeviceID)
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	return u, f, x
}

func offlineFeed(f *fakeFeed) {
	f.avail, f.availAt = video.Offline, time.Date(2026, 12, 25, 18, 30, 0, 0, time.Local)
	f.status = video.Status{State: video.Connecting}
}

func hasText(u *UI, sub string) bool {
	return slices.ContainsFunc(u.lastTexts, func(s string) bool { return strings.Contains(s, sub) })
}

func TestOffline_CameraViewSaysOffline(t *testing.T) {
	u, _, _ := cameraWith(t, offlineFeed)
	if !hasText(u, "Offline") || hasText(u, "Connecting") {
		t.Fatalf("texts %q: an offline camera says Offline, not Connecting", u.lastTexts)
	}
	if st, ok := u.viewStatus(); !ok || st.Label != "Offline" || st.Icon != icOffline {
		t.Fatalf("chip %+v", st)
	}
	if !hasText(u, "since") {
		t.Fatalf("texts %q: no 'since …'", u.lastTexts)
	}
}

func TestOffline_GridCellSaysOffline(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.recordTexts = true
	u.d.Settings.HideSidebar = true
	for _, d := range a.cams {
		offlineFeed(feeds.feed(d.DeviceID))
	}
	u.ShowGrid()
	c.advance(10 * time.Second)
	frame(u, 1280, 800)
	frame(u, 1280, 800)
	if !hasText(u, "Offline") || hasText(u, "Connecting") {
		t.Fatalf("texts %q: offline cells say Offline, not Connecting", u.lastTexts)
	}
}

func TestOffline_NoThumbnail(t *testing.T) {
	u, _, x := cameraWith(t, func(f *fakeFeed) {
		offlineFeed(f)
		f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
	})
	x.frame(u, 1280, 800)
	x.r.WakeupTime() // clear earlier requests
	x.frame(u, 1280, 800)
	if at, ok := x.r.WakeupTime(); ok && at.Sub(x.now) < 500*time.Millisecond {
		t.Fatalf("a frame is due in %v: an offline camera with no picture has nothing to animate", at.Sub(x.now))
	}
	if !hasText(u, "Offline") {
		t.Fatalf("texts %q", u.lastTexts)
	}
}

func TestFailed_ChipAndOverlayAgree(t *testing.T) {
	u, _, _ := cameraWith(t, func(f *fakeFeed) {
		f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
	})
	st, ok := u.viewStatus()
	if !ok || st.Color != darkPalette.Warn || st.Icon != icWarning {
		t.Fatalf("failed chip %+v: want the warning glyph in the dark palette's warn colour, as the overlay", st)
	}
}

func TestVideoGlass_DarkColoursInLight(t *testing.T) {
	restoreColours(t) // the light appearance below changes the shared colours
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		paint0(gtx, videoTint, image.Pt(200, 60))
		at(gtx, 10, 20, func(gtx layout.Context) layout.Dimensions {
			return u.statusDot(gtx, Status{Label: "Connecting…", Icon: icSchedule, Color: colWarn})
		})
	})
	u.d.Settings.Appearance = "light"
	p := newPix(t, 200, 60)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	dark, light := 0, 0
	for y := 18; y < 34; y++ {
		for xx := 8; xx < 22; xx++ {
			c := img.RGBAAt(xx, y)
			if nearColour(c, darkPalette.Warn, 12) {
				dark++
			}
			if nearColour(c, lightPalette.Warn, 12) {
				light++
			}
		}
	}
	if dark == 0 || light > 0 {
		t.Fatalf("dot pixels: %d dark-palette warn, %d light-palette warn; glass is dark in both appearances", dark, light)
	}
	if onVideo(lightPalette.Person) != darkPalette.Person || onVideo(lightPalette.TextSecondary) != darkPalette.TextSecondary {
		t.Fatal("onVideo doesn't map light-palette colours to their dark twins")
	}
}

func TestTryNow_CallsRetry(t *testing.T) {
	u, f, x := cameraWith(t, func(f *fakeFeed) {
		f.canRetry = true
		f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
	})
	b, ok := boundsOf(x, "Try now")
	if !ok {
		t.Fatalf("no Try now (texts %q)", u.lastTexts)
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	if f.retries != 1 {
		t.Fatalf("RetryNow called %d times, want 1", f.retries)
	}
}

func TestTryNow_HiddenWithoutSupport(t *testing.T) {
	_, _, x := cameraWith(t, func(f *fakeFeed) {
		f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
	})
	if _, ok := boundsOf(x, "Try now"); ok {
		t.Fatal("Try now shown for a feed that can't retry at once")
	}
}

func TestNoPicture_SnapshotDisabled(t *testing.T) {
	u, f, x := cameraWith(t, func(f *fakeFeed) {})
	b, ok := boundsOf(x, "Snapshot (S)")
	if !ok {
		t.Fatal("no Snapshot button")
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	if u.toast != "" {
		t.Fatalf("toast %q: Snapshot is disabled while there is no picture", u.toast)
	}
	f.mu.Lock()
	f.frame, f.status = testPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
	f.mu.Unlock()
	u.pointerMoved() // playing: the controls show after a move
	x.frame(u, 1280, 800)
	b, _ = boundsOf(x, "Snapshot (S)") // the capsule moved into the picture (thin bars)
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	u.Drain()
	x.frame(u, 1280, 800)
	if !u.snap.on {
		t.Fatalf("no snapshot card after a snapshot with a picture (toast %q)", u.toast)
	}
}

// paint0 fills a rectangle from the origin.
func paint0(gtx layout.Context, c color.NRGBA, size image.Point) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
}
