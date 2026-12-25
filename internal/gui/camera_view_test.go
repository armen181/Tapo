package gui

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/unit"

	"tapo-go/internal/relay"
	"tapo-go/internal/video"
)

func TestCameraLayout(t *testing.T) {
	for _, c := range []struct {
		w            unit.Dp
		open, hidden bool
		want         camLayout
	}{
		{1920, true, false, camLayout{list: true, panel: true}},
		{1920, false, false, camLayout{list: true}},
		{1920, true, true, camLayout{panel: true, listDrawer: true}},
		{1280, true, false, camLayout{panel: true, listDrawer: true}},
		{800, true, false, camLayout{panelSheet: true, listDrawer: true}},
		{400, false, false, camLayout{listDrawer: true}},
	} {
		if got := cameraLayout(c.w, c.open, c.hidden); got != c.want {
			t.Errorf("cameraLayout(%v,%v,%v) = %+v, want %+v", c.w, c.open, c.hidden, got, c.want)
		}
	}
}

// playing opens camera i with a picture playing.
func playing(t *testing.T, i int) (*UI, *fakeAccount, *fakeFeeds) {
	t.Helper()
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[i].DeviceID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.OpenCamera(a.cams[i].DeviceID)
	return u, a, feeds
}

func TestCamera_VideoNotSmallerThanBefore(t *testing.T) {
	u, _, _ := playing(t, 0)
	frame(u, 1280, 800)
	if w := u.cam.videoRect.Dx(); w < 1100 {
		t.Fatalf("video %d dp wide at 1280 (stage 6 gave 720)", w)
	}
}

func TestPanel_DefaultAndRemembered(t *testing.T) {
	u, a, _ := playing(t, 0)
	frame(u, 1920, 1000)
	if !u.cam.panelOpen || u.cam.panelTab != tabControls {
		t.Fatalf("1920 wide, never set: open %v tab %d", u.cam.panelOpen, u.cam.panelTab)
	}
	v, b, _ := playing(t, 0)
	frame(v, 1280, 800)
	if v.cam.panelOpen {
		t.Fatal("1280 wide, never set: the panel starts closed")
	}
	v.togglePanel()
	v.setPanelTab(tabInfo)
	if v.d.Settings.Panel != "info" {
		t.Fatalf("saved %q", v.d.Settings.Panel)
	}
	v.Back()
	v.OpenCamera(b.cams[1].DeviceID)
	frame(v, 1280, 800)
	if !v.cam.panelOpen || v.cam.panelTab != tabInfo {
		t.Fatalf("reopened: open %v tab %d", v.cam.panelOpen, v.cam.panelTab)
	}
	v.togglePanel()
	if v.d.Settings.Panel != "none" {
		t.Fatalf("closed: saved %q", v.d.Settings.Panel)
	}
	_ = a
}

func TestCamera_ResizeSheetBecomesPanel(t *testing.T) {
	u, _, _ := playing(t, 0)
	frame(u, 800, 700)
	u.togglePanel()
	frame(u, 800, 700)
	if !u.cam.sheetShown {
		t.Fatal("800 wide: the panel is a bottom sheet")
	}
	frame(u, 1280, 800)
	if u.cam.sheetShown || !u.cam.panelBeside {
		t.Fatalf("1280 wide: sheet %v beside %v", u.cam.sheetShown, u.cam.panelBeside)
	}
}

func TestOverlay_StaysWhileFocusedInside(t *testing.T) {
	u, _, _ := playing(t, 0)
	c := &clock{t: time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)}
	u.d.Now = c.now
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	for i := 0; i < 30 && u.ringTag != &u.cam.snap; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != &u.cam.snap {
		t.Fatalf("Tab never reached Snapshot (ring on %v)", u.ringTag)
	}
	c.advance(10 * time.Second)
	x.frame(u, 1280, 800)
	if !u.overlayVisible(c.now()) {
		t.Fatal("the controls hid while the keyboard focus was on them")
	}
}

func TestOverlay_StaysWhileMenuOpen(t *testing.T) {
	u, _, _ := playing(t, 0)
	c := &clock{t: time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)}
	u.d.Now = c.now
	u.pointerMoved()
	frame(u, 1280, 800)
	u.openMenu(&u.cam.panelBtn, []MenuItem{{Label: "x"}}, nil, TipBelow)
	c.advance(10 * time.Second)
	if !u.overlayVisible(c.now()) {
		t.Fatal("the controls hid under an open menu")
	}
}

func TestOverlay_KeepControlsSetting(t *testing.T) {
	u, _, _ := playing(t, 0)
	c := &clock{t: time.Date(2026, 12, 26, 10, 0, 0, 0, time.Local)}
	u.d.Now = c.now
	u.pointerMoved()
	u.d.Settings.KeepControls = true
	c.advance(10 * time.Second)
	if !u.overlayVisible(c.now()) {
		t.Fatal("Keep video controls visible is on")
	}
}

func TestOverlay_ClickToggles(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	u.onVideoClicks(1)
	if u.overlayVisible(u.d.Now()) {
		t.Fatal("a click on the video hides the shown controls")
	}
	u.onVideoClicks(1)
	if !u.overlayVisible(u.d.Now()) {
		t.Fatal("a second click shows them again")
	}
}

func TestShortcuts_CameraKeys(t *testing.T) {
	u, a, feeds, ctl, _ := ptzUI(t)
	l := &fakeListen{}
	u.d.Listen = l
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	var x routed
	x.frame(u, 1280, 800)
	press := func(k key.Name) {
		x.key(k, 0)
		x.frame(u, 1280, 800)
		u.Drain()
	}
	press("2")
	if got := ctl.log(); len(got) == 0 || got[len(got)-1] != "goto 2" {
		t.Fatalf("2: %v", got)
	}
	press("M")
	if !l.Active() {
		t.Fatal("M didn't start listening")
	}
	press("S")
	if !strings.Contains(u.toast, "Snapshot") {
		t.Fatalf("S: toast %q", u.toast)
	}
	press("I")
	if !u.cam.panelOpen {
		t.Fatal("I didn't open the panel")
	}
	press("Q")
	if u.cameraQuality(u.cameraID) != relay.QualitySD {
		t.Fatal("Q didn't switch to SD")
	}
	before := u.cameraID
	press("]")
	if u.cameraID == before {
		t.Fatal("] didn't move to the next camera")
	}
	press("[")
	if u.cameraID != before {
		t.Fatalf("[ went to %s, want %s", u.cameraID, before)
	}
	_ = a
}

func TestShortcuts_ArrowsPanTilt(t *testing.T) {
	u, _, feeds, ctl, c := ptzUI(t)
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	var x routed
	x.frame(u, 1280, 800)
	x.r.Queue(key.Event{Name: key.NameRightArrow, State: key.Press})
	for i := 0; i < 3; i++ {
		x.frame(u, 1280, 800)
		u.Drain()
		c.advance(100 * time.Millisecond)
	}
	x.r.Queue(key.Event{Name: key.NameRightArrow, State: key.Release})
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	u.Drain()
	got := ctl.moveLog()
	if len(got) < 2 || got[0] != "move 10,0" || got[len(got)-1] != "stop" {
		t.Fatalf("arrow press/release: %v", got)
	}
}

func TestShortcuts_NotWhileTyping(t *testing.T) {
	u, _, feeds, _, _ := ptzUI(t)
	l := &fakeListen{}
	u.d.Listen = l
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	var x routed
	x.frame(u, 1280, 800)
	u.openSavePreset()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	for _, k := range []key.Name{"S", "M"} {
		x.key(k, 0)
		x.frame(u, 1280, 800)
	}
	u.Drain()
	if l.Active() || strings.Contains(u.toast, "Snapshot") {
		t.Fatalf("a shortcut fired while typing: listening %v toast %q", l.Active(), u.toast)
	}
}

func TestShortcuts_SingleKeysOff(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.NoSingleKeys = true
	var x routed
	x.frame(u, 1280, 800)
	x.key("S", 0)
	x.frame(u, 1280, 800)
	u.Drain()
	if strings.Contains(u.toast, "Snapshot") {
		t.Fatal("S worked with single-key shortcuts off")
	}
	x.key("2", key.ModShortcut)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenEvents {
		t.Fatalf("Ctrl+2 must still work: %v", u.Screen())
	}
}
