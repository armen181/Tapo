package gui

import (
	"image"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
)

// listKit is a 300×200 list of rows 30 px tall.
func listKit(t *testing.T, rows *int, l *widget.List) *UI {
	t.Helper()
	return motionKit(t, func(u *UI, gtx layout.Context) {
		gtx.Constraints = layout.Exact(image.Pt(300, 200))
		u.scrollList(gtx, l, *rows, func(gtx layout.Context, i int) layout.Dimensions {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 30)}
		})
	})
}

// thumbPixels counts pixels in column x (from y 0 to 200) brighter than
// the background.
func thumbPixels(img *image.RGBA, x int) int {
	bg := img.RGBAAt(150, 100)
	n := 0
	for y := 0; y < 200; y++ {
		if c := img.RGBAAt(x, y); int(c.R)-int(bg.R) > 25 {
			n++
		}
	}
	return n
}

func wheel(x *routed, p f32.Point, dy float32) {
	x.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: p, Scroll: f32.Pt(0, dy)})
}

func TestScroll_HiddenUntilScrolled(t *testing.T) {
	rows := 50
	var l widget.List
	u := listKit(t, &rows, &l)
	p := newPix(t, 300, 200)
	var x routed
	x.advance(0)
	p.frame(t, u, &x)
	if n := thumbPixels(p.frame(t, u, &x), 300-6); n != 0 {
		t.Fatalf("%d thumb pixels at rest, want none", n)
	}
	wheel(&x, f32.Pt(150, 100), 60)
	p.frame(t, u, &x)
	x.advance(200 * time.Millisecond)
	if n := thumbPixels(p.frame(t, u, &x), 300-6); n < 20 {
		t.Fatalf("%d thumb pixels after a scroll, want a visible thumb within 3 dp of the edge", n)
	}
	if n := thumbPixels(p.frame(t, u, &x), 300-12); n != 0 {
		t.Fatalf("the thumb is wider than 6 dp (%d pixels at 12 dp from the edge)", n)
	}
}

func TestScroll_FadesAfterIdle(t *testing.T) {
	rows := 50
	var l widget.List
	u := listKit(t, &rows, &l)
	var x routed
	x.advance(0)
	x.frame(u, 300, 200)
	wheel(&x, f32.Pt(150, 100), 60)
	x.frame(u, 300, 200)
	s := u.scrollOf(&l)
	var wake time.Time
	var woke bool
	vis := func(after time.Duration) float32 {
		x.advance(after)
		x.frame(u, 300, 200)
		wake, woke = x.r.WakeupTime() // reading it clears it
		return s.v
	}
	vis(50 * time.Millisecond)
	if v := vis(850 * time.Millisecond); v < 0.99 {
		t.Fatalf("thumb %v at 0.9 s, want shown", v)
	}
	if at, ok := wake, woke; !ok || at.Sub(x.now) != 100*time.Millisecond {
		t.Fatalf("wake-up %v (%v) at 0.9 s, want one at the 1 s hold's end", at.Sub(x.now), ok)
	}
	vis(100 * time.Millisecond) // the wake-up frame starts the fade
	if v := vis(150 * time.Millisecond); v <= 0 || v >= 1 {
		t.Fatalf("thumb %v at 1.15 s, want fading", v)
	}
	if v := vis(250 * time.Millisecond); v != 0 {
		t.Fatalf("thumb %v at 1.4 s, want gone", v)
	}
	if d, ok := settledWakeupKit(u, &x, 300, 200); ok {
		t.Fatalf("a frame is pending %v after the thumb faded", d)
	}
}

// settledWakeupKit is settledWakeup for kit layouts.
func settledWakeupKit(u *UI, x *routed, w, h int) (time.Duration, bool) {
	x.frame(u, w, h)
	at, ok := x.r.WakeupTime()
	if !ok {
		return 0, false
	}
	return at.Sub(x.now), true
}

func TestScroll_WidensOnHover(t *testing.T) {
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
	s := u.scrollOf(&l)
	if s.v == 0 && !s.hovered {
		t.Fatal("hovering the track doesn't show the thumb")
	}
	if w := s.thumb.Dx(); w != 10 {
		t.Fatalf("hovered thumb %d px wide, want 10", w)
	}
	x.send(pointer.Move, f32.Pt(100, 100), 0)
	x.frame(u, 300, 200)
	if w := s.thumb.Dx(); w != 6 {
		t.Fatalf("thumb %d px wide off the track, want 6", w)
	}
}

func TestScroll_DragMovesList(t *testing.T) {
	rows := 50
	var l widget.List
	u := listKit(t, &rows, &l)
	var x routed
	x.advance(0)
	x.frame(u, 300, 200)
	x.send(pointer.Move, f32.Pt(292, 10), 0)
	x.frame(u, 300, 200)
	x.advance(200 * time.Millisecond)
	x.frame(u, 300, 200)
	s := u.scrollOf(&l)
	c := s.thumb.Min.Add(s.thumb.Max).Div(2)
	from := f32.Pt(float32(c.X), float32(c.Y))
	x.send(pointer.Press, from, pointer.ButtonPrimary)
	x.frame(u, 300, 200)
	for i := 1; i <= 5; i++ {
		x.send(pointer.Move, from.Add(f32.Pt(0, float32(20*i))), pointer.ButtonPrimary)
		x.frame(u, 300, 200)
	}
	x.send(pointer.Release, from.Add(f32.Pt(0, 100)), 0)
	x.frame(u, 300, 200)
	x.frame(u, 300, 200)
	if l.Position.First == 0 {
		t.Fatalf("dragging the thumb 100 px didn't scroll (first %d)", l.Position.First)
	}
}

func TestScroll_HiddenWhenFits(t *testing.T) {
	rows := 3
	var l widget.List
	u := listKit(t, &rows, &l)
	var x routed
	x.advance(0)
	x.frame(u, 300, 200)
	wheel(&x, f32.Pt(150, 50), 60)
	x.frame(u, 300, 200)
	x.send(pointer.Move, f32.Pt(292, 50), 0)
	x.frame(u, 300, 200)
	if s := u.scrollOf(&l); s.v != 0 {
		t.Fatalf("thumb %v for a list that fits", s.v)
	}
}

func TestScroll_TakesNoWidth(t *testing.T) {
	u, _, _ := signedInUI(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	left := tileBounds(t, &x, u, "Padest")
	right := tileBounds(t, &x, u, "avto")
	lm, rm := left.Min.X-u.contentOrigin.X, 1280-right.Max.X
	if d := lm - rm; d < -1 || d > 1 {
		t.Fatalf("tile margins: left %d, right %d", lm, rm)
	}
	u.pickLiveView(1)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	gr := u.grid.rects[1].Add(u.grid.origin)
	if d := gr.Max.X - right.Max.X; d < -1 || d > 1 {
		t.Fatalf("grid's right edge %d, tiles' %d", gr.Max.X, right.Max.X)
	}
}

func TestShortcuts_LastRowReachable(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.recordTexts = true
	var x routed
	x.frame(u, 1280, 700)
	u.openShortcuts()
	x.frame(u, 1280, 700)
	x.frame(u, 1280, 700)
	last := shortcuts[len(shortcuts)-1].Keys
	s := u.scrollOf(&u.dlg.list)
	if !slices.Contains(u.lastTexts, last) && !s.fadeShown {
		t.Fatal("the shortcut list is cut off with no fade to say there is more")
	}
	for i := 0; i < 30 && !slices.Contains(u.lastTexts, last); i++ {
		wheel(&x, f32.Pt(640, 350), 80)
		x.frame(u, 1280, 700)
	}
	if !slices.Contains(u.lastTexts, last) {
		t.Fatalf("the last shortcut %q never shows", last)
	}
}
