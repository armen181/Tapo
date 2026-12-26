package gui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func centre(t *testing.T, x *routed, label string) f32.Point {
	t.Helper()
	b, ok := boundsOf(x, label)
	if !ok {
		t.Fatalf("no %q on screen", label)
	}
	return f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2)
}

// sidebarBounds finds a labelled control inside the sidebar (camera names
// are on the tiles too).
func sidebarBounds(t *testing.T, x *routed, u *UI, label string) image.Rectangle {
	t.Helper()
	var found []image.Rectangle
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Label == label {
				found = append(found, n.Desc.Bounds)
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	side := image.Rect(0, 0, u.contentOrigin.X, 1<<20)
	if u.contentOrigin.X == 0 {
		side = image.Rect(0, 0, 8+int(u.sidebarW())+8, 1<<20)
	}
	for _, b := range found {
		if b.In(side) {
			return b
		}
	}
	t.Fatalf("no %q in the sidebar (found %v)", label, found)
	return image.Rectangle{}
}

func mid(b image.Rectangle) f32.Point {
	return f32.Pt(float32(b.Min.X+b.Max.X)/2, float32(b.Min.Y+b.Max.Y)/2)
}

func TestSidebar_DockedAt1000OverlayBelow(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	if u.contentOrigin.X < 248 {
		t.Fatalf("content at %v with the sidebar docked, want x ≥ 248", u.contentOrigin)
	}
	x.frame(u, 900, 700)
	if u.contentOrigin.X != 0 || u.side.overlayOpen {
		t.Fatalf("900 dp: content at %v, overlay %v — want the sidebar hidden", u.contentOrigin, u.side.overlayOpen)
	}
	x.click(centre(t, &x, "Show the sidebar"))
	x.frame(u, 900, 700)
	x.frame(u, 900, 700)
	if !u.side.overlayOpen {
		t.Fatal("the toolbar's sidebar button didn't slide the sidebar in")
	}
	if _, ok := boundsOf(&x, "Events"); !ok {
		t.Fatal("the overlay sidebar has no Events row")
	}
	x.key(key.NameEscape, 0)
	x.frame(u, 900, 700)
	if u.side.overlayOpen || u.Screen() != ScreenCameras {
		t.Fatalf("Esc: overlay %v, screen %v — want the sidebar closed, Live kept", u.side.overlayOpen, u.Screen())
	}
}

func TestSidebar_ToggleRemembered(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	x.key(`\`, key.ModShortcut)
	x.frame(u, 1280, 800)
	u.Drain()
	if !u.d.Settings.HideSidebar || u.contentOrigin.X != 0 {
		t.Fatalf("Ctrl+\\: hidden %v, content at %v", u.d.Settings.HideSidebar, u.contentOrigin)
	}
	if !LoadSettings(u.d.Settings.path).HideSidebar {
		t.Fatal("the hidden sidebar wasn't saved")
	}
}

func TestSidebar_CameraRowOpensCamera(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	name := a.cams[1].Name()
	x.click(mid(sidebarBounds(t, &x, u, name)))
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCamera || u.cameraID != a.cams[1].DeviceID {
		t.Fatalf("screen %v camera %q, want %q open", u.Screen(), u.cameraID, a.cams[1].DeviceID)
	}
}

func TestSidebar_RightClickCameraMenu(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	p := mid(sidebarBounds(t, &x, u, a.cams[2].Name()))
	x.send(pointer.Move, p, 0)
	x.send(pointer.Press, p, pointer.ButtonSecondary)
	x.send(pointer.Release, p, 0)
	x.frame(u, 1280, 800)
	var labels []string
	for _, it := range u.menu.items {
		labels = append(labels, it.Label)
	}
	if !slices.Equal(labels, []string{"Open", "Show in grid", "Info"}) {
		t.Fatalf("camera menu %q", labels)
	}
	u.chooseMenu(2)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCamera || u.cameraID != a.cams[2].DeviceID || !u.cam.panelOpen || u.cam.panelTab != tabInfo {
		t.Fatalf("Info: screen %v camera %q panel %v tab %v", u.Screen(), u.cameraID, u.cam.panelOpen, u.cam.panelTab)
	}
}

func TestSidebar_ShowInGrid(t *testing.T) {
	u, a, _ := signedInUI(t, 9)
	u.d.Settings.GridLayout = 4
	var x routed
	x.frame(u, 1280, 800)
	id := a.cams[7].DeviceID
	u.showInGrid(id)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenGrid || !slices.Contains(u.d.Settings.Grid, id) {
		t.Fatalf("screen %v grid %v, want %q in the grid", u.Screen(), u.d.Settings.Grid, id)
	}
}

func TestSidebar_HighlightSlides(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	live, events := u.side.rows[0].Min.Y, u.side.rows[1].Min.Y
	u.ShowEvents()
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	if y := int(u.side.hlY.x); !(y > live && y < events) {
		t.Fatalf("highlight at y=%d 60 ms after the change, want between %d and %d", y, live, events)
	}
	for i := 0; i < 40; i++ {
		x.advance(25 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if y := int(u.side.hlY.x + 0.5); y != events {
		t.Fatalf("highlight settled at %d, want %d", y, events)
	}
}

func TestSidebar_ResizeByDrag(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	edge := float32(8 + 232 - 2)
	drag := func(from, to float32) {
		x.send(pointer.Move, f32.Pt(from, 400), 0)
		x.send(pointer.Press, f32.Pt(from, 400), pointer.ButtonPrimary)
		x.frame(u, 1280, 800)
		x.send(pointer.Move, f32.Pt(to, 400), pointer.ButtonPrimary)
		x.frame(u, 1280, 800)
		x.send(pointer.Release, f32.Pt(to, 400), 0)
		x.frame(u, 1280, 800)
	}
	drag(edge, edge+200)
	u.Drain()
	if u.d.Settings.SidebarW != 320 || LoadSettings(u.d.Settings.path).SidebarW != 320 {
		t.Fatalf("width after dragging +200: %d (saved %d), want 320", u.d.Settings.SidebarW, LoadSettings(u.d.Settings.path).SidebarW)
	}
	edge = float32(8 + 320 - 2)
	drag(edge, edge-300)
	if u.d.Settings.SidebarW != 200 {
		t.Fatalf("width after dragging −300: %d, want 200", u.d.Settings.SidebarW)
	}
}

func TestSidebar_CameraViewStartsHidden(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	u.OpenCamera(a.cams[0].DeviceID)
	x.frame(u, 1280, 800)
	if w := u.cam.videoRect.Dx(); w != 1280 {
		t.Fatalf("camera view at 1280: video %d wide, want 1280 (sidebar hidden, panel closed)", w)
	}
	x.key(`\`, key.ModShortcut)
	x.frame(u, 1280, 800)
	if !u.d.Settings.SidebarInCamera || u.cam.videoRect.Dx() >= 1280 {
		t.Fatalf("Ctrl+\\ in the camera view: remembered %v, video %d", u.d.Settings.SidebarInCamera, u.cam.videoRect.Dx())
	}
	if u.d.Settings.HideSidebar {
		t.Fatal("the camera view's choice changed the library screens' sidebar")
	}
}

func TestSidebar_RapidToggleEndsInLastState(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 900, 700)
	for i := 0; i < 3; i++ {
		u.toggleSidebar()
		x.advance(15 * time.Millisecond)
		x.frame(u, 900, 700)
	}
	x.advance(time.Second)
	x.frame(u, 900, 700)
	if !u.side.overlayOpen || !u.side.show.on {
		t.Fatal("three toggles: want the sidebar open and settled")
	}
}

func TestSidebar_LongNamesEllipsize(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	long := strings.TrimSpace(strings.Repeat("Front yard camera ", 4)[:60])
	a.cams[1].Alias = long
	// The row's box can't overflow (it is laid out at the row's width); the
	// text inside it must stop short of the row's padding, with an ellipsis.
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	img := p.frame(t, u, x)
	b := sidebarBounds(t, x, u, long)
	maxX := -1
	for y := b.Min.Y + 4; y < b.Max.Y-4; y++ {
		for xx := b.Min.X; xx < b.Max.X; xx++ {
			if nearColour(img.RGBAAt(xx, y), colText, 60) {
				maxX = max(maxX, xx)
			}
		}
	}
	if maxX < 0 {
		t.Fatal("no text in the long name's row")
	}
	if maxX > b.Max.X-gtx8() {
		t.Fatalf("the long name's text reaches x %d in a row ending at %d: it should be cut with an ellipsis", maxX, b.Max.X)
	}
}

func gtx8() int { return 8 }

func TestShell_NoBottomBar(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 400, 700)
	if u.contentOrigin.X != 0 || len(u.navRects) != 0 {
		t.Fatalf("400 dp: content at %v, nav %v — want the whole window for content", u.contentOrigin, u.navRects)
	}
	if _, ok := boundsOf(&x, "Show the sidebar"); !ok {
		t.Fatal("no sidebar button in the toolbar at 400 dp")
	}
}

func TestTransition_PushAndPop(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	u.OpenCamera(a.cams[0].DeviceID)
	x.frame(u, 1280, 800)
	x.advance(30 * time.Millisecond)
	x.frame(u, 1280, 800)
	if u.transOffset.X <= 0 {
		t.Fatalf("pushing a camera: content offset %v at 30 ms, want it coming from the right", u.transOffset)
	}
	x.advance(600 * time.Millisecond)
	x.frame(u, 1280, 800)
	if u.transOffset != (u.transOffset) || u.transOffset.X != 0 {
		t.Fatalf("offset %v after the push", u.transOffset)
	}
	u.Back()
	x.frame(u, 1280, 800)
	x.advance(30 * time.Millisecond)
	x.frame(u, 1280, 800)
	if u.transOffset.X >= 0 {
		t.Fatalf("going back: offset %v at 30 ms, want it coming from the left", u.transOffset)
	}
}

func TestToolbar_TitleSubtitle(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.recordTexts = true
	frame(u, 1280, 800)
	if !slices.Contains(u.lastTexts, "Live") || !slices.Contains(u.lastTexts, u.liveSummaryNow()) {
		t.Fatalf("texts %q", u.lastTexts)
	}
}

func TestShell_AccountMenuItems(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	x.click(centre(t, &x, "Account"))
	x.frame(u, 1280, 800)
	var labels []string
	for _, it := range u.menu.items {
		if !it.Separator {
			labels = append(labels, it.Label)
		}
	}
	if len(labels) != 4 || !u.menu.items[0].Disabled || labels[1] != "Preferences…" || labels[2] != "Keyboard shortcuts" || labels[3] != "Sign out" {
		t.Fatalf("account menu %q", labels)
	}
}

func TestShell_CtrlCommaOpensSettings(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	x.key(",", key.ModShortcut)
	x.frame(u, 1280, 800)
	if !u.prefs.open {
		t.Fatalf("Ctrl+, didn't open Preferences (screen %v)", u.Screen())
	}
}
