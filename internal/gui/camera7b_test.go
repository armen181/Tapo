package gui

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/video"
)

func TestCamera_NextCameraWraps(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	u.OpenCamera(a.cams[2].DeviceID)
	u.nextCamera(1)
	if u.cameraID != a.cams[0].DeviceID {
		t.Fatalf("after the last camera: %s", u.cameraID)
	}
	u.nextCamera(-1)
	if u.cameraID != a.cams[2].DeviceID {
		t.Fatalf("before the first camera: %s", u.cameraID)
	}
}

func TestCamera_SwitchReleasesAtOnce(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	ida, idb := a.cams[0].DeviceID, a.cams[1].DeviceID
	u.OpenCamera(ida)
	u.switchCamera(idb)
	if _, rel := feeds.feed(ida).counts(); rel != 1 || feeds.feed(ida).releasedNow != 1 {
		t.Fatalf("A released %d times (%d at once), want 1 at once", rel, feeds.feed(ida).releasedNow)
	}
	if acq, _ := feeds.feed(idb).counts(); acq != 1 {
		t.Fatalf("B acquired %d times, want 1", acq)
	}
	if u.cameraID != idb || u.Screen() != ScreenCamera {
		t.Fatalf("camera %q screen %v", u.cameraID, u.Screen())
	}
}

func TestCamera_QuickSwitchingBalanced(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	for _, i := range []int{1, 2, 0} {
		u.switchCamera(a.cams[i].DeviceID)
		frame(u, 1280, 800)
	}
	u.Back()
	for _, c := range a.cams {
		if acq, rel := feeds.feed(c.DeviceID).counts(); acq != rel {
			t.Fatalf("%s acquired %d released %d", c.Alias, acq, rel)
		}
	}
}

func TestCamera_NoCameraList(t *testing.T) {
	u, _, _ := playing(t, 0)
	frame(u, 1280, 800)
	if w := u.cam.videoRect.Dx(); w != 1280 {
		t.Fatalf("video %d wide at 1280 with the sidebar and inspector closed, want 1280", w)
	}
}

func TestCamera_CamerasButtonShowsSidebar(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	var x routed
	x.frame(u, 900, 700)
	x.click(centre(t, &x, "Cameras"))
	x.frame(u, 900, 700)
	if !u.side.overlayOpen {
		t.Fatal("Cameras didn't slide the sidebar in")
	}
}

// liveClock makes the UI's clock follow the router's frame clock.
func liveClock(u *UI, x *routed) {
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
}

func TestCamera_ControlsFadeAndDrift(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.ReduceMotion = false
	var x routed
	liveClock(u, &x)
	u.pointerMoved()
	x.frame(u, 1280, 800)
	x.advance(300 * time.Millisecond) // they fade in on arrival
	x.frame(u, 1280, 800)
	if u.cam.ovV != 1 || u.cam.ovDrift != 0 {
		t.Fatalf("shown: %v drift %d", u.cam.ovV, u.cam.ovDrift)
	}
	x.advance(overlayHide)
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	if !(u.cam.ovV > 0 && u.cam.ovV < 1) || u.cam.ovDrift <= 0 {
		t.Fatalf("60 ms into hiding: shown %v, drift %d — want fading and drifting", u.cam.ovV, u.cam.ovDrift)
	}
	x.advance(time.Second)
	x.frame(u, 1280, 800)
	if u.cam.ovV != 0 {
		t.Fatalf("hidden: %v", u.cam.ovV)
	}
}

func TestCamera_BottomCapsuleCentred(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	hd, ok1 := boundsOf(&x, "HD")
	full, ok2 := boundsOf(&x, "Fullscreen (F)")
	if !ok1 || !ok2 {
		t.Fatal("bottom controls missing")
	}
	if mid := (hd.Min.X + full.Max.X) / 2; abs(mid-640) > 6 {
		t.Fatalf("bottom capsule centred at %d, want 640", mid)
	}
}

func TestCamera_BackdropOnlyWhenVisible(t *testing.T) {
	u, _, _ := playing(t, 0)
	var x routed
	liveClock(u, &x)
	u.pointerMoved()
	x.frame(u, 1280, 800)
	if u.cam.glass.builds == 0 {
		t.Fatal("no blurred backdrop while the controls show")
	}
	x.advance(overlayHide + time.Second)
	x.frame(u, 1280, 800)
	n := u.cam.glass.builds
	for i := 0; i < 5; i++ {
		x.advance(time.Second)
		x.frame(u, 1280, 800)
	}
	if u.cam.glass.builds != n {
		t.Fatalf("backdrop rebuilt %d times while the controls were hidden", u.cam.glass.builds-n)
	}
}

func TestCamera_ReduceTransparencySolid(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.ReduceTransparency = true
	u.pointerMoved()
	frame(u, 1280, 800)
	if u.cam.glass.builds != 0 {
		t.Fatal("the video was blurred for glass with Reduce transparency on")
	}
}

func TestPTZPad_PKeyToggles(t *testing.T) {
	u, _, feeds, _, _ := ptzUI(t)
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	if _, ok := boundsOf(&x, "Turn right (→)"); ok {
		t.Fatal("pad shown before asking")
	}
	x.key("P", 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if _, ok := boundsOf(&x, "Turn right (→)"); !ok {
		t.Fatal("P didn't show the pan & tilt pad")
	}
}

func TestPTZPad_HoldAndTap(t *testing.T) {
	u, _, feeds, ctl, _ := ptzUI(t)
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.cam.pad = true
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	pt := centre(t, &x, "Turn right (→)")
	x.send(pointer.Press, pt, pointer.ButtonPrimary)
	x.frame(u, 1280, 800)
	x.send(pointer.Release, pt, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	u.Drain()
	if got := ctl.moveLog(); len(got) < 2 || got[0] != "move 10,0" || got[len(got)-1] != "stop" {
		t.Fatalf("press/release on the pad's right arrow: %v", got)
	}
}

func TestInspector_Placement(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.Panel = "controls"
	u.cam.panelInit = false
	frame(u, 1280, 800)
	if !u.cam.panelBeside || u.cam.videoRect.Dx() != 1280-336 {
		t.Fatalf("1280: beside %v, video %d (want 944)", u.cam.panelBeside, u.cam.videoRect.Dx())
	}
	frame(u, 900, 700)
	if !u.cam.panelFloat || u.cam.videoRect.Dx() != 900 {
		t.Fatalf("900: floating %v, video %d (want the full 900)", u.cam.panelFloat, u.cam.videoRect.Dx())
	}
	frame(u, 400, 700)
	if !u.cam.sheetShown {
		t.Fatal("400: want a bottom sheet")
	}
}

func TestInspector_SegmentedKeys(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.Panel = "controls"
	u.cam.panelInit = false
	var x routed
	x.frame(u, 1280, 800)
	first := &u.cam.panelSeg.btns[0]
	for i := 0; i < 40 && u.ringTag != first; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != first {
		t.Fatalf("Tab never reached the inspector's tabs (ring on %v)", u.ringTag)
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.cam.panelTab == tabControls {
		t.Fatal("Right on the inspector's tabs didn't move to the next tab")
	}
}

func TestCamera_BracketHUD(t *testing.T) {
	u, a, _ := playing(t, 0)
	var x routed
	liveClock(u, &x)
	u.recordTexts = true
	x.frame(u, 1280, 800)
	x.key("]", 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if !slices.Contains(u.lastTexts, a.cams[1].Name()) || u.cam.hud != a.cams[1].Name() {
		t.Fatalf("no HUD with %q (texts %q)", a.cams[1].Name(), u.lastTexts)
	}
	x.advance(2 * time.Second)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.cam.hud != "" {
		t.Fatal("the HUD stayed")
	}
}

func TestCamera_SwitchCrossfade(t *testing.T) {
	u, a, feeds := playing(t, 0)
	u.d.Settings.ReduceMotion = false
	var x routed
	liveClock(u, &x)
	x.frame(u, 1280, 800)
	u.switchCamera(a.cams[1].DeviceID)
	x.frame(u, 1280, 800)
	if !u.cam.prevOK {
		t.Fatal("the last camera's frame wasn't kept while the new one starts")
	}
	f := feeds.feed(a.cams[1].DeviceID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{200, 40, 40, 255}), video.Status{State: video.Playing}
	x.frame(u, 1280, 800)
	for i := 0; i < 20; i++ {
		x.advance(30 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if u.cam.prevOK {
		t.Fatal("the old frame stayed after the new one faded in")
	}
	_ = f32.Point{}
}
