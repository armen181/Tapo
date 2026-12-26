package gui

import (
	"errors"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// Final review, stage 7c: one test per fixed finding.

func TestFix7c_SwitcherParkedPointerKeepsKeys(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	// Park the pointer over the third result.
	rows := u.switcher.rect
	p := f32.Pt(float32(rows.Min.X+rows.Dx()/2), float32(rows.Min.Y+gtxRowY(2)))
	x.send(pointer.Move, p, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	start := u.switcher.sel
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.switcher.sel != start+1 {
		t.Fatalf("↓ with the pointer parked: selection %d, want %d", u.switcher.sel, start+1)
	}
	typeText(u, x, 1280, 800, "a")
	if u.switcher.sel != 0 {
		t.Fatalf("typing left the selection at %d, want the best match (0)", u.switcher.sel)
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if u.cameraID != "avto-id" {
		t.Fatalf("Enter after typing \"a\" opened %q, want the prefix match avto", u.cameraID)
	}
}

// gtxRowY is the middle of result row i below the switcher's top (field,
// paddings, 40 dp rows at 1:1).
func gtxRowY(i int) int { return 8 + 40 + 8 + 8 + 40*i + 20 }

func TestFix7c_NarrowEventsArrowsFocusRows(t *testing.T) {
	u, _, clips := clipEvents(t, 6)
	var x routed
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	for i := 0; i < 3; i++ {
		x.key(key.NameDownArrow, 0)
		x.frame(u, 800, 700)
		x.frame(u, 800, 700)
	}
	if n := len(*clips); n != 0 {
		t.Fatalf("↓ on the narrow list started %d clips nobody sees", n)
	}
	if want := u.rowButton(u.evs.shown[2].ID); u.ringTag != want {
		t.Fatal("↓↓↓ on the narrow list didn't move the keyboard focus to the third row")
	}
}

func TestFix7c_OfflineCameraViewGrey(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[0].DeviceID)
	f.thumb = solidPicture(640, 360, colorRGBA(230, 60, 30))
	f.avail, f.availAt = video.Offline, time.Now().Add(-time.Hour)
	f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
	u.OpenCamera(a.cams[0].DeviceID)
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	u.Drain()
	p.frame(t, u, x)
	c := p.frame(t, u, x).RGBAAt(300, 300)
	if d := int(c.R) - int(c.B); d > 12 || d < -12 {
		t.Fatalf("offline camera view pixel %v: the last picture should be grey", c)
	}
	if int(c.R)+int(c.G)+int(c.B) < 30 {
		t.Fatalf("offline camera view pixel %v: black, want the grey picture", c)
	}
}

func TestFix7c_AppearanceRingFades(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.d.Settings.ReduceMotion = false
	u.openPrefs(prefsAppearance)
	p := newPix(t, 1280, 800)
	x := &routed{}
	x.advance(0)
	for i := 0; i < 40; i++ {
		x.advance(16 * time.Millisecond)
		p.frame(t, u, x)
	}
	b, ok := boundsOf(x, "System")
	if !ok {
		t.Fatal("no System look")
	}
	u.closePrefs()
	p.frame(t, u, x)
	for i := 0; i < 5; i++ {
		x.advance(16 * time.Millisecond)
		p.frame(t, u, x)
	}
	img := p.frame(t, u, x)
	for xx := b.Min.X - 8; xx < b.Max.X+8; xx++ {
		for yy := b.Min.Y - 8; yy < b.Min.Y+70; yy++ {
			if nearColour(img.RGBAAt(xx, yy), colAccent, 6) {
				t.Fatalf("a fully opaque accent ring pixel at %d,%d while Preferences fades out", xx, yy)
			}
		}
	}
}

func TestFix7c_WheelOverShownTrackScrolls(t *testing.T) {
	rows := 50
	var l widget.List
	u := listKit(t, &rows, &l)
	var x routed
	x.advance(0)
	x.frame(u, 300, 200)
	x.send(pointer.Move, f32.Pt(292, 100), 0)
	x.frame(u, 300, 200)
	x.advance(200 * time.Millisecond)
	x.frame(u, 300, 200)
	before := l.Position
	wheel(&x, f32.Pt(292, 100), 60)
	x.frame(u, 300, 200)
	x.frame(u, 300, 200)
	if l.Position.First == before.First && l.Position.Offset == before.Offset {
		t.Fatal("the wheel over the shown scrollbar track didn't scroll the list")
	}
}

func TestFix7c_WheelZoomOneStepPerNotch(t *testing.T) {
	for _, c := range []struct {
		name  string
		steps []float32
		want  float32
	}{
		{"X11 notch (10 px)", []float32{-10}, 1.25},
		{"Windows notch (120 px)", []float32{-120}, 1.25},
		{"touchpad (8 × 5 px)", []float32{-5, -5, -5, -5, -5, -5, -5, -5}, 1.25},
	} {
		u, x := zoomView(t)
		pic := u.cam.picRect
		ctr := u.cam.videoRect.Min.Add(pic.Min.Add(pic.Max).Div(2))
		for _, dy := range c.steps {
			wheel(x, f32.Pt(float32(ctr.X), float32(ctr.Y)), dy)
			x.frame(u, 1280, 800)
		}
		if !near32(u.cam.zoom.level(), c.want, 0.01) {
			t.Errorf("%s: level %v, want %v", c.name, u.cam.zoom.level(), c.want)
		}
	}
}

func TestFix7c_BadgePopsAfterClear(t *testing.T) {
	u, _, _ := eventsUI(t, 4)
	u.d.Settings.ReduceMotion = false
	u.newEvents = 3
	p := newPix(t, 1280, 800)
	x := &routed{}
	x.advance(0)
	for i := 0; i < 3; i++ {
		x.advance(300 * time.Millisecond)
		p.frame(t, u, x)
	}
	u.newEvents = 0            // visited Events
	for i := 0; i < 140; i++ { // longer than an unused animation lives
		x.advance(16 * time.Millisecond)
		p.frame(t, u, x)
	}
	u.newEvents = 1
	p.frame(t, u, x)
	x.advance(30 * time.Millisecond)
	_, _, popped := redSpan(p.frame(t, u, x), 240)
	for i := 0; i < 8; i++ {
		x.advance(100 * time.Millisecond)
		p.frame(t, u, x)
	}
	_, _, rest := redSpan(p.frame(t, u, x), 240)
	if rest == 0 || popped <= rest {
		t.Fatalf("badge width %d px 30 ms after 0 → 1, %d settled: it should pop", popped, rest)
	}
}

func TestFix7c_ShortcutSheetHasNewKeys(t *testing.T) {
	var keys []string
	for _, s := range shortcuts {
		keys = append(keys, s.Keys+" "+s.What)
	}
	for _, want := range []string{"+ / - / 0", "J / K", "Newer / older event", "F or double-click"} {
		if !slices.ContainsFunc(keys, func(k string) bool { return contains(k, want) }) {
			t.Errorf("no %q in the shortcut list %q", want, keys)
		}
	}
}

func contains(s, sub string) bool { return len(sub) <= len(s) && (s == sub || indexOf(s, sub) >= 0) }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestFix7c_TryNowOnlyWhenFailed(t *testing.T) {
	_, _, x := cameraWith(t, func(f *fakeFeed) {
		offlineFeed(f) // offline, but connecting right now
		f.canRetry = true
	})
	if _, ok := boundsOf(x, "Try now"); ok {
		t.Fatal("Try now shown while the camera is already connecting (it would do nothing)")
	}
	u, _, x2 := cameraWith(t, func(f *fakeFeed) {
		offlineFeed(f)
		f.canRetry = true
		f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
	})
	_ = u
	if _, ok := boundsOf(x2, "Try now"); !ok {
		t.Fatal("no Try now on a failed offline camera")
	}
}

func TestFix7c_SwitcherOnCameraViewKeepsFullscreen(t *testing.T) {
	u, a, feeds := signedInUI(t, 3)
	f := feeds.feed(a.cams[0].DeviceID)
	f.frame = testPicture(1280, 720, colorRGBA(40, 140, 200))
	u.OpenCamera(a.cams[0].DeviceID)
	u.setFullscreen(true)
	x := &routed{}
	x.frame(u, 1280, 800)
	acquired := f.acquired
	u.openSwitcher()
	x.frame(u, 1280, 800)
	u.pickSwitch(switchItem{cam: &a.cams[0], label: a.cams[0].Name()}, false)
	if f.acquired != acquired || f.released != 0 {
		t.Fatalf("picking the open camera restarted its feed (acquired %d→%d, released %d)", acquired, f.acquired, f.released)
	}
	u.openSwitcher()
	x.frame(u, 1280, 800)
	u.pickSwitch(switchItem{cam: &a.cams[1], label: a.cams[1].Name()}, false)
	x.frame(u, 1280, 800)
	if !u.fullscreen || u.cameraID != a.cams[1].DeviceID {
		t.Fatalf("fullscreen %v camera %q after picking another camera", u.fullscreen, u.cameraID)
	}
}

func TestFix7c_WindowFullscreenKeepsEventsList(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var x routed
	x.frame(u, 1280, 800)
	u.rowButton(u.evs.shown[0].ID).Click()
	x.frame(u, 1280, 800)
	u.setWindowMode(true) // the window manager made the window fullscreen
	x.frame(u, 1280, 800)
	if _, ok := boundsOf(&x, "All"); !ok {
		t.Fatal("a window-manager fullscreen hid the Events list")
	}
}

func TestFix7c_ClipFullscreenEndsOnNoClipEvent(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var full []bool
	u.d.Fullscreen = func(on bool) { full = append(full, on) }
	var x routed
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[0]) // has a clip
	x.frame(u, 800, 700)
	x.key("F", 0)
	x.frame(u, 800, 700)
	u.stepEvent(1) // shown[1] has no clip
	x.frame(u, 800, 700)
	if u.fullscreen {
		t.Fatalf("still fullscreen on an event without a clip (calls %v)", full)
	}
}

func TestFix7c_UnseenDotKeepsRowsAligned(t *testing.T) {
	u, _, _ := eventsUI(t, 6)
	u.d.Settings.EventsSeenAt = evNow.Add(-2 * time.Hour) // e0, e1 unseen
	u.ShowEvents()
	u.Drain()
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	img := p.frame(t, u, x)
	textStart := func(id string) int {
		b, ok := boundsOf(x, eventKind(u.evs.items[indexOfEvent(u, id)]).Label+" at "+u.evs.items[indexOfEvent(u, id)].Camera+", "+eventWhen(u.evs.items[indexOfEvent(u, id)].Time, u.d.Now()))
		if !ok {
			t.Fatalf("no row %s", id)
		}
		y := b.Min.Y + 8 + 9 // the first line's middle
		for xx := b.Min.X + 120; xx < b.Max.X; xx++ {
			for dy := -4; dy <= 4; dy++ {
				if nearColour(img.RGBAAt(xx, y+dy), colText, 50) {
					return xx
				}
			}
		}
		return -1
	}
	unseen, seen := textStart("e0"), textStart("e4")
	if unseen < 0 || seen < 0 || unseen-seen > 1 || seen-unseen > 1 {
		t.Fatalf("kind label starts at x %d on an unseen row, %d on a seen one", unseen, seen)
	}
}

func indexOfEvent(u *UI, id string) int {
	for i, e := range u.evs.items {
		if e.ID == id {
			return i
		}
	}
	return 0
}

func TestFix7c_KeyboardSeekShowsTransport(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[0])
	x.frame(u, 800, 700)
	steps(u, x, 800, 700, 3600*time.Millisecond)
	if u.ev.tV != 0 {
		t.Fatalf("transport %v, want hidden before the key", u.ev.tV)
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 800, 700)
	steps(u, x, 800, 700, 300*time.Millisecond)
	if u.ev.tV < 0.99 {
		t.Fatalf("transport %v after → (seek): it should show the new time", u.ev.tV)
	}
}

func TestFix7c_ShowAllInEventsClearsKind(t *testing.T) {
	u, a, _ := eventsUI(t, 6)
	u.evs.kind = 1 // Person, from an earlier visit
	u.OpenCamera(a.cams[0].DeviceID)
	frame(u, 1920, 1000)
	u.setPanelTab(tabEvents)
	u.Drain()
	frame(u, 1920, 1000)
	u.cam.ev.showAll.Click()
	frame(u, 1920, 1000)
	if u.evs.kind != 0 {
		t.Fatalf("kind %d after Show all in Events, want All", u.evs.kind)
	}
}

func TestFix7c_RefreshErrorToasts(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	a.refreshErr = errors.New("network is unreachable")
	frame(u, 1280, 800)
	u.Drain()
	u.refreshNow()
	u.Drain()
	frame(u, 1280, 800)
	if u.toast == "" || !u.toastIsErr {
		t.Fatalf("toast %q (error %v) after a failed refresh", u.toast, u.toastIsErr)
	}
}

var _ = tapo.Event{}
