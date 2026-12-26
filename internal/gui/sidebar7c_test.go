package gui

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
)

func TestSidebar_DockSprings(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	x.frame(u, 1280, 800)
	x.advance(time.Second)
	x.frame(u, 1280, 800)
	docked := u.contentOrigin.X
	if docked == 0 {
		t.Fatal("sidebar not docked at 1280")
	}
	x.key(`\`, key.ModShortcut)
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	if o := u.contentOrigin.X; o <= 0 || o >= docked {
		t.Fatalf("content at x %d 60 ms after hiding the sidebar: want it moving from %d to 0", o, docked)
	}
	for i := 0; i < 50; i++ {
		x.advance(16 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if o := u.contentOrigin.X; o != 0 {
		t.Fatalf("content at x %d once settled, want 0", o)
	}
}

func TestSidebar_ResizeSnaps(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	x.frame(u, 1280, 800)
	x.advance(time.Second)
	x.frame(u, 1280, 800)
	x.advance(16 * time.Millisecond)
	x.frame(u, 900, 800) // below the docking width
	if o := u.contentOrigin.X; o != 0 {
		t.Fatalf("content at x %d right after the window narrowed: resizing doesn't animate", o)
	}
}

func TestSidebar_CameraSelectionSlides(t *testing.T) {
	u, a, _ := signedInUI(t, 6)
	u.d.Settings.SidebarInCamera = true
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.OpenCamera(a.cams[0].DeviceID)
	x.frame(u, 1280, 800)
	x.advance(time.Second)
	x.frame(u, 1280, 800)
	from := u.side.hlRect
	if from.Empty() {
		t.Fatal("no highlight on the open camera's row")
	}
	u.switchCamera(a.cams[3].DeviceID)
	x.frame(u, 1280, 800)
	x.advance(40 * time.Millisecond)
	x.frame(u, 1280, 800)
	mid := u.side.hlRect
	for i := 0; i < 50; i++ {
		x.advance(16 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	to := u.side.hlRect
	if to.Min.Y <= from.Min.Y {
		t.Fatalf("highlight %v → %v: want it on a lower row", from, to)
	}
	if mid.Min.Y <= from.Min.Y || mid.Min.Y >= to.Min.Y {
		t.Fatalf("highlight at y %d 40 ms in: want it between %d and %d", mid.Min.Y, from.Min.Y, to.Min.Y)
	}
}

// rowFill renders and returns a sidebar Library row's fill point.
func rowFill(t *testing.T, u *UI, x *routed, p *pix, row int) (img *image.RGBA, at image.Point) {
	t.Helper()
	img = p.frame(t, u, x)
	if row >= len(u.navRects) {
		t.Fatalf("no sidebar row %d", row)
	}
	b := u.navRects[row]
	return img, image.Pt(b.Max.X-6, b.Min.Y+b.Dy()/2)
}

func TestSidebar_InactiveWindowNeutral(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	u.setWindowFocused(false)
	img, at := rowFill(t, u, x, p, 0)
	if c := img.RGBAAt(at.X, at.Y); !nearColour(c, curPalette.SelInactive, 6) {
		t.Fatalf("selected row %v while the window is inactive, want the neutral %v", c, curPalette.SelInactive)
	}
	u.setWindowFocused(true)
	img, at = rowFill(t, u, x, p, 0)
	if c := img.RGBAAt(at.X, at.Y); !nearColour(c, colAccent, 8) {
		t.Fatalf("selected row %v with the window focused, want the accent", c)
	}
}

func TestEvents_InactiveWindowNeutral(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	u.rowButton(u.evs.items[2].ID).Click()
	p.frame(t, u, x)
	if u.evs.sel == "" {
		t.Fatal("no selected event")
	}
	u.setWindowFocused(false)
	p.frame(t, u, x)
	img := p.frame(t, u, x)
	var r image.Rectangle // the selected row, right of the sidebar
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Selected && n.Desc.Bounds.Min.X >= u.contentOrigin.X && n.Desc.Bounds.Dy() >= 50 && r.Empty() { // a row, not the kind segments
				r = n.Desc.Bounds
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	if r.Empty() {
		t.Fatal("no selected row")
	}
	if c := img.RGBAAt(r.Max.X-4, r.Min.Y+r.Dy()/2); !nearColour(c, curPalette.SelInactive, 6) {
		t.Fatalf("selected event row %v while the window is inactive, want %v", c, curPalette.SelInactive)
	}
}

func TestWindowFocus_IgnoredUntilReported(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	u.windowConfigFocus(false) // a platform that never says "focused"
	if u.unfocused {
		t.Fatal("unfocused before the system ever reported focus")
	}
	u.windowConfigFocus(true)
	u.windowConfigFocus(false)
	if !u.unfocused {
		t.Fatal("not unfocused after losing a reported focus")
	}
}
