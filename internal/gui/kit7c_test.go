package gui

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// redSpan finds the badge's red pixels in the sidebar: the vertical span
// and the width at the span's middle row.
func redSpan(img *image.RGBA, maxX int) (top, bottom, width int) {
	top, bottom = -1, -1
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < maxX; x++ {
			if nearColour(img.RGBAAt(x, y), colBadge, 30) {
				if top < 0 {
					top = y
				}
				bottom = y
				break
			}
		}
	}
	if top < 0 {
		return -1, -1, 0
	}
	mid := (top + bottom) / 2
	for x := 0; x < maxX; x++ {
		if nearColour(img.RGBAAt(x, mid), colBadge, 30) {
			width++
		}
	}
	return top, bottom, width
}

func TestBadge_CentredCapsule(t *testing.T) {
	u, _, _ := eventsUI(t, 4)
	u.newEvents = 3
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	top, bottom, _ := redSpan(img, 240)
	if top < 0 {
		t.Fatal("no badge")
	}
	if h := bottom - top + 1; h > 24 {
		t.Fatalf("badge %d px tall, want a capsule ≤ 24", h)
	}
	ev, ok := boundsOf(&x, "Events")
	if !ok {
		t.Fatal("no Events row")
	}
	rowMid := (ev.Min.Y + ev.Max.Y) / 2
	if mid := (top + bottom) / 2; mid < rowMid-1 || mid > rowMid+1 {
		t.Fatalf("badge centre y %d, row centre %d", mid, rowMid)
	}
}

func TestBadge_PopsWhenCountRises(t *testing.T) {
	u, _, _ := eventsUI(t, 4)
	u.d.Settings.ReduceMotion = false
	u.newEvents = 3
	p := newPix(t, 1280, 800)
	var x routed
	for i := 0; i < 3; i++ {
		x.advance(300 * time.Millisecond)
		p.frame(t, u, &x)
	}
	u.newEvents = 5
	p.frame(t, u, &x)
	x.advance(30 * time.Millisecond)
	_, _, popped := redSpan(p.frame(t, u, &x), 240)
	for i := 0; i < 6; i++ {
		x.advance(100 * time.Millisecond)
		p.frame(t, u, &x)
	}
	_, _, rest := redSpan(p.frame(t, u, &x), 240)
	if rest == 0 || popped <= rest {
		t.Fatalf("badge width %d px 30 ms after the rise, %d settled: it should pop", popped, rest)
	}
}

func TestSwitch_DisabledKeepsTrack(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		var tag int
		u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
			paint.FillShape(gtx.Ops, panelGroupFill(), clip.Rect{Max: image.Pt(100, 60)}.Op())
			at(gtx, 20, 20, func(gtx layout.Context) layout.Dimensions {
				return u.drawSwitch(gtx.Disabled(), u.anim(&tag), true, false)
			})
		})
		u.d.Settings.Appearance = look
		p := newPix(t, 100, 60)
		var x routed
		p.frame(t, u, &x)
		img := p.frame(t, u, &x)
		got, bg := img.RGBAAt(26, 31), panelGroupFill()
		d := max(absDiff(got.R, bg.R), absDiff(got.G, bg.G), absDiff(got.B, bg.B))
		if d < 12 {
			t.Errorf("%s: disabled on-switch track %v vs group fill %v: the track vanished", look, got, bg)
		}
	}
}

func absDiff(a, b uint8) int {
	if a > b {
		return int(a - b)
	}
	return int(b - a)
}

func TestAppearanceRing_NotClipped(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsAppearance)
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	b, ok := boundsOf(&x, "System")
	if !ok {
		t.Fatal("no System look")
	}
	y := b.Min.Y + 5 + 26 // the preview is inset 5 dp in its button (the ring fits inside)
	has := func(x0, x1 int) bool {
		for x := x0; x <= x1; x++ {
			if nearColour(img.RGBAAt(x, y), colAccent, 40) {
				return true
			}
		}
		return false
	}
	if !has(b.Min.X, b.Min.X+4) || !has(b.Max.X-5, b.Max.X-1) {
		t.Fatalf("the selected look's ring is missing at its sides (bounds %v)", b)
	}
}

func TestTextSize_Segmented(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.d.Settings.Appearance = "dark"
	u.openPrefs(prefsAppearance)
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	sel, ok := boundsOf(&x, "100 %")
	if !ok {
		t.Fatal("no 100 % choice")
	}
	if c := img.RGBAAt(sel.Min.X+4, (sel.Min.Y+sel.Max.Y)/2); nearColour(c, colAccent, 30) {
		t.Fatalf("the selected text size is accent-filled (%v); choices use the neutral thumb", c)
	}
	other, _ := boundsOf(&x, "90 %")
	c, bg := img.RGBAAt(other.Min.X+3, (other.Min.Y+other.Max.Y)/2), panelGroupFill()
	if max(absDiff(c.R, bg.R), absDiff(c.G, bg.G), absDiff(c.B, bg.B)) < 10 {
		t.Fatalf("the text size control's track %v is invisible on its group %v", c, bg)
	}
	b, _ := boundsOf(&x, "125 %")
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	p.frame(t, u, &x)
	if u.d.Settings.TextScale != 1.25 {
		t.Fatalf("text scale %v after clicking 125 %%", u.d.Settings.TextScale)
	}
}

func TestCheckbox_TickTiming(t *testing.T) {
	pts := tickPoints()
	d1 := math.Hypot(float64(pts[1].X-pts[0].X), float64(pts[1].Y-pts[0].Y))
	d2 := math.Hypot(float64(pts[2].X-pts[1].X), float64(pts[2].Y-pts[1].Y))
	poly := tickPolyline(float32(d1 / (d1 + d2)))
	end := poly[len(poly)-1]
	if math.Abs(float64(end.X-pts[1].X)) > 0.05 || math.Abs(float64(end.Y-pts[1].Y)) > 0.05 {
		t.Fatalf("at the corner's share of the length the tick ends at %v, want the corner %v", end, pts[1])
	}
	if l := len32(f32.Pt(3, 4)); math.Abs(l-5) > 1e-6 {
		t.Fatalf("len32(3,4) = %v, want 5", l)
	}
}

func TestMenu_ScaleSpring(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	u.openAccountMenu()
	x.frame(u, 1280, 800)
	x.advance(160 * time.Millisecond)
	x.frame(u, 1280, 800)
	if v := u.menu.f.value(layoutNow(x.now), 140*time.Millisecond, false); v < 1 {
		t.Fatalf("menu fade %v at 160 ms, want done", v)
	}
	if !u.menu.sc.moving() || u.menu.sc.x >= 1 {
		t.Fatalf("menu scale %v (moving %v) after the fade: the scale should follow its own spring", u.menu.sc.x, u.menu.sc.moving())
	}
	for i := 0; i < 10; i++ {
		x.advance(100 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if u.menu.sc.moving() || u.menu.sc.x != 1 {
		t.Fatalf("menu scale %v not settled at 1", u.menu.sc.x)
	}
}

func TestContextMenu_OriginFromPress(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	var x routed
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	tb := tileBounds(t, &x, u, "Padest")
	p := f32.Pt(float32(tb.Min.X+40), float32(tb.Min.Y+40))
	x.send(pointer.Move, p, 0)
	x.send(pointer.Press, p, pointer.ButtonSecondary)
	x.send(pointer.Release, p, 0)
	x.send(pointer.Move, p.Add(f32.Pt(0, -60)), 0) // off the tile, same frame
	x.frame(u, 1280, 800)
	if u.menu.ctx == nil {
		t.Fatal("no context menu")
	}
	if got := u.menu.origin.Add(u.menu.at); got != p.Round() {
		t.Fatalf("menu at %v in the window, want the press point %v", got, p.Round())
	}
}

func TestMenu_FlipsAboveNearBottom(t *testing.T) {
	var b widget.Clickable
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		at(gtx, 20, 260, func(gtx layout.Context) layout.Dimensions {
			if b.Clicked(gtx) {
				u.openMenu(&b, []MenuItem{{Label: "One"}, {Label: "Two"}, {Label: "Three"}, {Label: "Four"}}, func(int) {}, TipBelow)
			}
			d := u.popupButton(gtx, &b, "Pick", nil)
			u.menuAnchor(gtx, &b, d.Size)
			return d
		})
	})
	var x routed
	x.frame(u, 400, 300)
	x.send(pointer.Move, f32.Pt(40, 275), 0)
	x.frame(u, 400, 300)
	x.click(f32.Pt(40, 275))
	x.frame(u, 400, 300)
	x.frame(u, 400, 300)
	r, ok := menuItemBounds(&x, "Four")
	if !ok {
		t.Fatal("no menu")
	}
	// (Semantic bounds of deferred menu rows report an unbounded bottom;
	// the top is exact.)
	if r.Min.Y < 0 || r.Min.Y+20 > 260 {
		t.Fatalf("last item %v: a menu with no room below its button opens above it", r)
	}
}
