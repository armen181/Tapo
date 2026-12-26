package gui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func cellCentre(u *UI, i int) f32.Point {
	o := u.grid.origin.Add(u.grid.rects[i].Min).Add(u.grid.rects[i].Size().Div(2))
	return f32.Pt(float32(o.X), float32(o.Y))
}

// dragTo presses cell 0 and drags it over cell t, without releasing.
func dragTo(u *UI, x *routed, w, h, t int, frame func()) f32.Point {
	from, to := cellCentre(u, 0), cellCentre(u, t)
	x.send(pointer.Press, from, pointer.ButtonPrimary)
	frame()
	for _, p := range []f32.Point{from.Add(f32.Pt(40, 20)), from.Add(to.Sub(from).Mul(0.5)), to} {
		x.send(pointer.Move, p, pointer.ButtonPrimary)
		frame()
	}
	return to
}

func TestGrid_DragPlaceholder(t *testing.T) {
	u, _, _ := gridShown(t, false)
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	src := u.grid.origin.Add(u.grid.rects[0].Min).Add(image.Pt(20, 20))
	// A drag still over its own slot (over another cell, that cell's swap
	// preview fills the slot instead).
	from := cellCentre(u, 0)
	x.send(pointer.Press, from, pointer.ButtonPrimary)
	p.frame(t, u, x)
	for _, d := range []f32.Point{{X: 40, Y: 20}, {X: 60, Y: 40}} {
		x.send(pointer.Move, from.Add(d), pointer.ButtonPrimary)
		p.frame(t, u, x)
	}
	img := p.frame(t, u, x)
	if u.grid.drag != 0 {
		t.Fatal("not dragging")
	}
	if c := img.RGBAAt(src.X, src.Y); !nearColour(c, colControl, 8) {
		t.Fatalf("source slot %v while dragging, want the placeholder %v", c, colControl)
	}
}

func TestGrid_SwapPreview(t *testing.T) {
	u, _, _ := gridShown(t, true)
	x := &routed{}
	x.advance(0)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 200*time.Millisecond)
	src := u.grid.rects[0]
	dragTo(u, x, 1280, 800, 1, func() { x.frame(u, 1280, 800) })
	steps(u, x, 1280, 800, 500*time.Millisecond)
	if r := cellRectNow(u, 1); abs(r.Min.X-src.Min.X) > 4 || abs(r.Min.Y-src.Min.Y) > 4 {
		t.Fatalf("hovered target at %v, want it moved into the source slot %v", r, src)
	}
	away := u.grid.origin.Add(image.Pt(u.grid.rects[0].Min.X+10, u.grid.rects[0].Min.Y+10))
	x.send(pointer.Move, f32.Pt(float32(away.X), float32(away.Y)), pointer.ButtonPrimary)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 500*time.Millisecond)
	if r, own := cellRectNow(u, 1), u.grid.rects[1]; abs(r.Min.X-own.Min.X) > 4 {
		t.Fatalf("target at %v after the drag left it, want back at %v", r, own)
	}
}

func TestGrid_DoubleClickOpens(t *testing.T) {
	u, _, _ := gridShown(t, false)
	var x routed
	x.frame(u, 1280, 800)
	c := cellCentre(u, 2)
	id := u.grid.cells[2].DeviceID
	for i := 0; i < 2; i++ {
		x.send(pointer.Press, c, pointer.ButtonPrimary)
		x.send(pointer.Release, c, 0)
	}
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCamera || u.cameraID != id {
		t.Fatalf("screen %v camera %q after a double-click on cell 2 (%q)", u.Screen(), u.cameraID, id)
	}
}

func TestGrid_LayoutPickerIcons(t *testing.T) {
	u, _, _ := gridShown(t, false)
	u.recordTexts = true
	var x routed
	x.frame(u, 1280, 800)
	for _, tip := range []string{"1 camera", "4 cameras", "9 cameras"} {
		if _, ok := boundsOf(&x, tip); !ok {
			t.Fatalf("no %q choice", tip)
		}
	}
	for _, s := range []string{"1", "4", "9"} {
		for _, txt := range u.lastTexts {
			if txt == s {
				t.Fatalf("the layout picker shows the digit %q; it uses grid glyphs", s)
			}
		}
	}
}

func TestGrid_ResizeSnaps(t *testing.T) {
	u, _, _ := gridShown(t, true)
	x := &routed{}
	x.advance(0)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	x.advance(16 * time.Millisecond)
	x.frame(u, 1500, 900)
	if got, want := cellRectNow(u, 3), u.grid.rects[3]; got != want {
		t.Fatalf("cell 3 at %v right after a resize, want %v (resizing doesn't animate)", got, want)
	}
}
