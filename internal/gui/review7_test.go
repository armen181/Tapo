package gui

import (
	"image"
	"image/color"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/video"
)

// I1: the save-position dialog's name field gets its arrow keys.
func TestDialog_SavePositionArrowKeys(t *testing.T) {
	u, _, feeds, _, _ := ptzUI(t)
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	var x routed
	x.frame(u, 1280, 800)
	u.openSavePreset()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	u.cam.presetName.SetText("gate")
	u.cam.presetName.SetCaret(4, 4)
	x.frame(u, 1280, 800)
	x.key(key.NameLeftArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if s, _ := u.cam.presetName.Selection(); s != 3 {
		t.Fatalf("Left didn't move the caret in the name field (caret %d, want 3)", s)
	}
	if got := u.d.Settings.Panel; got != "" && got != "none" && !strings.Contains("controls ptz events info", got) {
		t.Fatalf("panel %q", got)
	}
}

// I1: Space on a dialog's focused button while an event clip is loaded.
func TestDialog_SpaceOnEventsScreen(t *testing.T) {
	u, _, clips := clipEvents(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.items[0])
	x.frame(u, 1280, 800)
	u.openShortcuts()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	x.key(key.NameSpace, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.modal() {
		t.Fatalf("Space on the focused Close didn't close the sheet (clip %v)", (*clips)[0].State())
	}
	if (*clips)[0].State() != video.ClipPlaying {
		t.Fatal("Space reached the clip behind the dialog")
	}
}

// I2: fullscreen is immersive even where the panel starts open.
func TestFullscreen_HidesPanel(t *testing.T) {
	u, _, _ := playing(t, 0)
	frame(u, 1920, 1080)
	if !u.cam.panelOpen {
		t.Fatal("the panel starts open at 1920")
	}
	u.setFullscreen(true)
	frame(u, 1920, 1080)
	if u.cam.sheetShown || u.cam.panelBeside || u.cam.panelSheet.on {
		t.Fatalf("fullscreen shows the panel (sheet %v beside %v)", u.cam.sheetShown, u.cam.panelBeside)
	}
	u.togglePanel() // asked for in fullscreen: it floats over the video
	frame(u, 1920, 1080)
	if !u.cam.panelFloat || !u.cam.panelSheet.on {
		t.Fatal("I in fullscreen must show the panel")
	}
	u.setFullscreen(false)
	frame(u, 1920, 1080)
	if !u.cam.panelBeside {
		t.Fatal("leaving fullscreen brings the panel back beside the video")
	}
}

// I3: a menu whose owner is gone closes; the next click works.
func TestMenu_OwnerGoneCloses(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	u.openAccountMenu()
	x.frame(u, 1280, 800)
	x.frame(u, 400, 700) // compact: no rail, no account button
	x.frame(u, 400, 700)
	if u.menu.owner != nil {
		t.Fatal("the menu stayed open after its button disappeared")
	}
	x.click(centre(t, &x, "Show the sidebar"))
	x.frame(u, 400, 700)
	x.frame(u, 400, 700)
	if !u.side.overlayOpen {
		t.Fatal("the first click after the resize was lost (the sidebar didn't open)")
	}
}

// I4: Down through a long Events list keeps the focus (the list scrolls).
func TestEvents_DownPastViewportKeepsFocus(t *testing.T) {
	u, _, _ := clipEvents(t, 30)
	var x routed
	x.frame(u, 1280, 800)
	first := u.rowButton(u.evs.shown[0].ID)
	for i := 0; i < 40 && !x.r.Source().Focused(first); i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	for i := 0; i < 15; i++ {
		x.key(key.NameDownArrow, 0)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
	}
	want := u.evs.shown[15].ID
	if u.evs.sel != want || !x.r.Source().Focused(u.rowButton(want)) {
		t.Fatalf("15 × Down: selection %q (want %q), focused %v", u.evs.sel, want, x.r.Source().Focused(u.rowButton(want)))
	}
}

// I5: Space (or a click) on the selected row pauses, not restarts.
func TestEvents_SpaceOnSelectedRowPauses(t *testing.T) {
	u, _, clips := clipEvents(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	first := u.rowButton(u.evs.shown[0].ID)
	for i := 0; i < 40 && !x.r.Source().Focused(first); i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	x.key(key.NameDownArrow, 0) // row 2 has a clip
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	n := len(*clips)
	c := (*clips)[n-1]
	x.key(key.NameSpace, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if len(*clips) != n || c.State() != video.ClipPaused {
		t.Fatalf("clips %d → %d, state %v: Space on the playing row must pause", n, len(*clips), c.State())
	}
}

// I6: the window title follows a camera switch inside the view.
func TestTitle_FollowsCameraSwitch(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var titles []string
	u.d.SetTitle = func(s string) { titles = append(titles, s) }
	u.OpenCamera(a.cams[0].DeviceID)
	u.nextCamera(1)
	if want := a.cams[1].Name() + " — Tapo Viewer"; len(titles) == 0 || titles[len(titles)-1] != want {
		t.Fatalf("titles %q, want last %q", titles, want)
	}
}

// m1: a real Esc key press hides a showing tooltip first.
func TestTooltip_EscKeyHidesIt(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	for i := 0; i < 40 && u.ringTag != &u.cam.snap; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if !u.tip.shown {
		t.Fatal("no tooltip on keyboard focus")
	}
	x.key(key.NameEscape, 0)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCamera || u.tip.shown {
		t.Fatalf("Esc: screen %v tip shown %v (the tooltip goes first)", u.Screen(), u.tip.shown)
	}
}

// m2: back on the mouse, the controls auto-hide again.
func TestOverlay_HidesAfterMouseDespiteFocus(t *testing.T) {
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
	r := u.cam.videoRect
	x.click(f32.Pt(float32(r.Min.X+r.Dx()/2), float32(r.Min.Y+r.Dy()/2)))
	x.frame(u, 1280, 800)
	c.advance(10 * time.Second)
	x.frame(u, 1280, 800)
	if u.overlayVisible(c.now()) {
		t.Fatal("after a mouse click and 10 s idle the controls must hide")
	}
}

// m3: a menu opened with the mouse shows no keyboard focus ring.
func TestMenu_MouseOpenedNoRing(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.ShowEvents()
	u.Drain()
	var x routed
	x.frame(u, 1280, 800)
	b, ok := boundsOf(&x, "All cameras")
	if !ok {
		t.Fatal("no camera button")
	}
	x.click(f32.Pt(float32(b.Min.X+5), float32(b.Min.Y+5)))
	for i := 0; i < 4; i++ {
		x.frame(u, 1280, 800)
	}
	if u.menu.owner == nil || u.ringTag != nil {
		t.Fatalf("menu open %v, ring %v (a mouse-opened menu has no ring)", u.menu.owner != nil, u.ringTag)
	}
}

func boundsOf(x *routed, label string) (image.Rectangle, bool) {
	n := findSemantic(x.r.AppendSemantics(nil), label)
	if n == nil {
		return image.Rectangle{}, false
	}
	return n.Desc.Bounds, true
}

// m4: the rail's labels get room for large text.
func TestShell_RailLabelsFitLargeText(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	frame(u, 1280, 800)
	normal := u.navRects[0].Dy()
	u.d.Settings.TextScale = 1.5
	frame(u, 1280, 800)
	if h := u.navRects[0].Dy(); h <= normal {
		t.Fatalf("rail item %d dp tall at 150 %% (%d at 100 %%): the label box must grow with the text", h, normal)
	}
}

// m5: the Text size choices fit a 360 dp window at 150 %.
func TestSettings_TextSizeFitsNarrow(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		u, _, _ := signedInUI(t, 4)
		u.d.Settings.TextScale = scale
		u.openPrefs(prefsAppearance)
		var x routed
		x.frame(u, 360, 480)
		for i := 0; i < 40; i++ {
			if _, ok := boundsOf(&x, "150 %"); ok {
				break
			}
			x.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: f32.Pt(200, 240), Scroll: f32.Pt(0, 60)})
			x.frame(u, 360, 480)
		}
		x.frame(u, 360, 480)
		if b, ok := boundsOf(&x, "150 %"); ok && b.Dx() >= 32 && b.Max.X <= 360 {
			continue // the segments fit
		}
		// Too narrow for the segments: a pop-up button lists the choices
		// (stage 7c ruling); the 150 % item must fit the window.
		cur := "100 %"
		if scale == 1.5 {
			cur = "150 %"
		}
		pb, ok := boundsOf(&x, cur)
		if !ok || pb.Max.X > 360 {
			t.Errorf("scale %v: no Text size pop-up (%v)", scale, pb)
			continue
		}
		x.click(f32.Pt(float32(pb.Min.X+pb.Dx()/2), float32(pb.Min.Y+pb.Dy()/2)))
		x.frame(u, 360, 480)
		x.frame(u, 360, 480)
		if u.menu.owner == nil {
			t.Errorf("scale %v: the Text size pop-up didn't open", scale)
			continue
		}
		var item image.Rectangle
		if b, ok := menuItemBounds(&x, "150 %"); ok {
			item = b
		}
		if item.Empty() || item.Max.X > 360 || item.Min.Y < 0 || item.Min.Y+20 > 480 { // a deferred row's bottom is unbounded
			t.Errorf("scale %v: the 150 %% item %v", scale, item)
		}
	}
}

// menuItemBounds is a menu row's bounds (the last node with the label:
// menus draw on top, after the screen).
func menuItemBounds(x *routed, label string) (image.Rectangle, bool) {
	var hit image.Rectangle
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Label == label {
				hit = n.Desc.Bounds
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	return hit, !hit.Empty()
}

// m5: the camera controls fit a 360 dp window while listening.
func TestCamera_ControlsFitNarrowWhileListening(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.d.Listen = &fakeListen{}
	u.d.Settings.TextScale = 1.5
	f := feeds.feed(a.cams[0].DeviceID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.OpenCamera(a.cams[0].DeviceID)
	u.toggleListen()
	u.Drain()
	u.pointerMoved()
	var x routed
	x.frame(u, 360, 480)
	x.frame(u, 360, 480)
	for _, l := range []string{"Back", "Snapshot (S)", "Leave fullscreen (F)", "Fullscreen (F)", "Stop listening (M)"} {
		if b, ok := boundsOf(&x, l); ok && !b.In(image.Rect(0, 0, 360, 480)) {
			t.Errorf("%q at %v, outside the window", l, b)
		}
	}
}

// m7: Settings doesn't search PATH for a notification tool every frame.
func TestSettings_CanNotifyOnce(t *testing.T) {
	u, _, _ := settingsUI(t)
	n := 0
	u.d.CanNotify = func() bool { n++; return true }
	u.ShowEvents()
	u.ShowSettings()
	u.Drain()
	for i := 0; i < 5; i++ {
		frame(u, 1280, 800)
	}
	if n > 1 {
		t.Fatalf("CanNotify ran %d times for 5 frames", n)
	}
}

// m8: dragging the seek bar jumps on release, to where it was let go.
func TestEventPlayer_SeekDrag(t *testing.T) {
	u, _, clips := clipEvents(t, 4)
	u.OpenEvent(u.evs.items[0])
	var x routed
	x.frame(u, 800, 700)
	c := (*clips)[0]
	bar, ok := boundsOf(&x, "Seek bar")
	if !ok || bar.Dx() == 0 {
		t.Fatal("no seek bar")
	}
	y := float32(bar.Min.Y + bar.Dy()/2)
	x.send(pointer.Press, f32.Pt(float32(bar.Min.X+bar.Dx()/4), y), pointer.ButtonPrimary)
	x.frame(u, 800, 700)
	for _, fx := range []float32{0.4, 0.6, 0.75} {
		x.send(pointer.Move, f32.Pt(float32(bar.Min.X)+fx*float32(bar.Dx()), y), pointer.ButtonPrimary)
		x.frame(u, 800, 700)
	}
	x.send(pointer.Release, f32.Pt(float32(bar.Min.X)+0.75*float32(bar.Dx()), y), 0)
	x.frame(u, 800, 700)
	want := 12 * time.Second // 75 % of 16 s
	if d := c.Position() - want; d < -300*time.Millisecond || d > 300*time.Millisecond {
		t.Fatalf("at %v after the drag, want ~%v", c.Position(), want)
	}
}

// m9: Reduce motion stops the connecting spinner from animating.
func TestReduceMotion_StillSpinner(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = true
	u.OpenCamera(a.cams[0].DeviceID) // connecting: no picture yet
	var x routed
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if at, ok := x.r.WakeupTime(); ok && at.Before(time.Now().Add(time.Second)) {
		t.Fatalf("a redraw is asked for at %v: something still animates", at)
	}
}

// m10: the Cameras/Grid switch keeps its names on narrow windows.
func TestLive_ViewSwitchNamedWhenNarrow(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 400, 700)
	for _, l := range []string{"Cameras", "Grid"} {
		if _, ok := boundsOf(&x, l); !ok {
			t.Errorf("no %q on a narrow window", l)
		}
	}
}

// m10: Tab onto the video draws a focus ring around it.
func TestCamera_VideoFocusRing(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	for i := 0; i < 20 && u.ringTag != &u.cam.hoverTag; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != &u.cam.hoverTag {
		t.Fatal("the focused video area has no focus ring")
	}
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 1280, 800)
	if u.ringTag != &u.cam.back {
		t.Fatalf("after the video, Tab goes to Back (visual order), not %v", u.ringTag)
	}
}

// m11: an info toast after an error toast has no error icon.
func TestToast_InfoAfterError(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	u.toastErr("Couldn't do it")
	u.toastFor("Saved", time.Second)
	if u.toastIsErr {
		t.Fatal("the info toast kept the error icon")
	}
}

// m12: Esc from a live view opened from an event goes back to Events.
func TestBack_FromLiveViewOfEvent(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	frame(u, 800, 700)
	u.OpenEvent(u.evs.items[0])
	frame(u, 800, 700)
	u.ev.live.Click()
	frame(u, 800, 700)
	u.escape()
	if s := u.Screen(); s != ScreenEvents && s != ScreenEvent {
		t.Fatalf("Esc went to %v", s)
	}
}

// m13: Left/Right within a row of tiles doesn't scroll the screen.
func TestLive_SideArrowsDontScroll(t *testing.T) {
	u, a, _ := signedInUI(t, 10)
	var x routed
	x.frame(u, 1280, 480) // shorter than the tiles: the list can scroll
	first := u.cardButton(a.cams[0].DeviceID)
	for i := 0; i < 20 && u.ringTag != first; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 480)
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 1280, 480)
	x.frame(u, 1280, 480)
	if u.camList.Position.First != 0 {
		t.Fatalf("Right in the first row scrolled the list to %d (the header jumps away)", u.camList.Position.First)
	}
}
