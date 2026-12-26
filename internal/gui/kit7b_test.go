package gui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/gpu/headless"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

// pix renders the UI through a router and a headless GPU window, so tests
// can look at the pixels an interaction produces.
type pix struct {
	win  *headless.Window
	w, h int
}

func newPix(t *testing.T, w, h int) *pix {
	t.Helper()
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	t.Cleanup(win.Release)
	return &pix{win: win, w: w, h: h}
}

func (p *pix) frame(t *testing.T, u *UI, x *routed) *image.RGBA {
	t.Helper()
	if x.now.IsZero() {
		x.now = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	}
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(p.w, p.h)), Now: x.now, Source: x.r.Source()}
	u.Layout(gtx)
	x.r.Frame(&ops)
	if err := p.win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, p.w, p.h))
	if err := p.win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func near8(a, b uint8, d int) bool { return int(a)-int(b) <= d && int(b)-int(a) <= d }

func nearColour(a color.RGBA, b color.NRGBA, d int) bool {
	return near8(a.R, b.R, d) && near8(a.G, b.G, d) && near8(a.B, b.B, d)
}

// at draws w at an offset.
func at(gtx layout.Context, x, y int, w layout.Widget) layout.Dimensions {
	defer op.Offset(image.Pt(x, y)).Push(gtx.Ops).Pop()
	return w(gtx)
}

func motionKit(t *testing.T, w func(u *UI, gtx layout.Context)) *UI {
	t.Helper()
	u, _ := kitUI(t, w)
	u.d.Settings.ReduceMotion = false
	return u
}

func TestButton_HoverFades(t *testing.T) {
	var b widget.Clickable
	u := motionKit(t, func(u *UI, gtx layout.Context) {
		at(gtx, 20, 20, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &b, "Hover me", BtnOpts{Variant: Ghost})
		})
	})
	p := newPix(t, 300, 100)
	var x routed
	p.frame(t, u, &x)
	x.send(pointer.Move, f32.Pt(60, 36), 0)
	rest := p.frame(t, u, &x).RGBAAt(24, 36)
	x.advance(25 * time.Millisecond)
	mid := p.frame(t, u, &x).RGBAAt(24, 36)
	x.advance(300 * time.Millisecond)
	full := p.frame(t, u, &x).RGBAAt(24, 36)
	if !nearColour(rest, colBg, 3) || !nearColour(full, colControlHover, 3) {
		t.Fatalf("rest %v (bg %v), full %v (hover %v)", rest, colBg, full, colControlHover)
	}
	if !(int(mid.R) > int(rest.R)+3 && int(mid.R) < int(full.R)-3) {
		t.Fatalf("hover did not fade: rest %d, 25 ms %d, full %d", rest.R, mid.R, full.R)
	}
}

func TestButton_PressScales(t *testing.T) {
	var b widget.Clickable
	u := motionKit(t, func(u *UI, gtx layout.Context) {
		at(gtx, 20, 20, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = 300
			return u.button(gtx, &b, "Press", BtnOpts{Wide: true})
		})
	})
	p := newPix(t, 340, 80)
	var x routed
	img := p.frame(t, u, &x)
	if c := img.RGBAAt(22, 36); !nearColour(c, colAccent, 4) {
		t.Fatalf("button edge at rest = %v, want accent %v", c, colAccent)
	}
	x.send(pointer.Press, f32.Pt(170, 36), pointer.ButtonPrimary)
	for i := 0; i < 10; i++ {
		x.advance(20 * time.Millisecond)
		img = p.frame(t, u, &x)
	}
	if c := img.RGBAAt(22, 36); nearColour(c, colAccent, 4) {
		t.Fatalf("pressed button did not shrink: edge pixel still %v", c)
	}
	x.send(pointer.Release, f32.Pt(170, 36), 0)
}

func thumbLeft(img *image.RGBA, y int, c color.NRGBA) int {
	for x := 0; x < img.Bounds().Dx(); x++ {
		if nearColour(img.RGBAAt(x, y), c, 6) {
			return x
		}
	}
	return -1
}

func TestSegmented_ThumbSlides(t *testing.T) {
	var s Segmented
	sel := 0
	u := motionKit(t, func(u *UI, gtx layout.Context) {
		at(gtx, 10, 10, func(gtx layout.Context) layout.Dimensions {
			d, _ := u.segmented(gtx, &s, []string{"One", "Two", "Three"}, nil, sel)
			return d
		})
	})
	p := newPix(t, 400, 60)
	var x routed
	y := 10 + 5
	x0 := thumbLeft(p.frame(t, u, &x), y, segThumb())
	sel = 2
	p.frame(t, u, &x)
	x.advance(60 * time.Millisecond)
	xm := thumbLeft(p.frame(t, u, &x), y, segThumb())
	x.advance(800 * time.Millisecond)
	x2 := thumbLeft(p.frame(t, u, &x), y, segThumb())
	if x0 < 0 || !(x0 < xm && xm < x2) {
		t.Fatalf("thumb x: start %d, 60 ms %d, end %d", x0, xm, x2)
	}
	u.d.Settings.ReduceMotion = true
	sel = 0
	if xr := thumbLeft(p.frame(t, u, &x), y, segThumb()); xr != x0 {
		t.Fatalf("reduce motion: thumb at %d, want %d at once", xr, x0)
	}
}

func knobCentre(img *image.RGBA, y, from, to int) int {
	sum, n := 0, 0
	for x := from; x < to; x++ {
		c := img.RGBAAt(x, y)
		if c.R > 240 && c.G > 240 && c.B > 240 {
			sum += x
			n++
		}
	}
	if n == 0 {
		return -1
	}
	return sum / n
}

func TestSwitch_KnobSlides(t *testing.T) {
	var b widget.Clickable
	on := false
	u := motionKit(t, func(u *UI, gtx layout.Context) {
		at(gtx, 0, 0, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = 300
			return u.switchRow(gtx, &b, "Status LED", "", on, false)
		})
	})
	p := newPix(t, 300, 60)
	var x routed
	img := p.frame(t, u, &x)
	y := 24 // the row is 48 tall; the switch is centred
	off := knobCentre(img, y, 200, 300)
	on = true
	p.frame(t, u, &x)
	x.advance(40 * time.Millisecond)
	mid := knobCentre(p.frame(t, u, &x), y, 200, 300)
	x.advance(600 * time.Millisecond)
	end := knobCentre(p.frame(t, u, &x), y, 200, 300)
	if off < 0 || !(off < mid && mid < end) {
		t.Fatalf("knob x: off %d, 40 ms %d, on %d", off, mid, end)
	}
}

func TestSlider_InactiveTrackVisible(t *testing.T) {
	f := &widget.Float{Value: 0}
	for _, look := range []string{"dark", "light"} {
		u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
			paint.FillShape(gtx.Ops, colSurface, clip.Rect{Max: gtx.Constraints.Max}.Op())
			at(gtx, 10, 10, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = 280
				d, _ := u.slider(gtx, f, "Volume")
				return d
			})
		})
		restoreColours(t)
		u.d.Settings.Appearance = look
		p := newPix(t, 300, 52)
		var x routed
		img := p.frame(t, u, &x)
		c := img.RGBAAt(230, 26)
		got := color.NRGBA{c.R, c.G, c.B, 255}
		if r := contrast(got, colSurface); r < 1.5 {
			t.Errorf("%s: inactive track %v on surface %v = %.2f, want ≥ 1.5", look, got, colSurface, r)
		}
	}
}

func TestCheckbox_LabelCentred(t *testing.T) {
	var b widget.Clickable
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		at(gtx, 10, 10, func(gtx layout.Context) layout.Dimensions {
			return u.checkbox(gtx, &b, "Stay signed in", true)
		})
	})
	p := newPix(t, 300, 60)
	var x routed
	img := p.frame(t, u, &x)
	boxTop, boxBot := -1, -1
	for y := 0; y < 60; y++ {
		if nearColour(img.RGBAAt(14, y), colAccent, 6) {
			if boxTop < 0 {
				boxTop = y
			}
			boxBot = y
		}
	}
	inkTop, inkBot := -1, -1
	for y := 0; y < 60; y++ {
		for xx := 40; xx < 200; xx++ {
			if c := img.RGBAAt(xx, y); c.R > 150 {
				if inkTop < 0 {
					inkTop = y
				}
				inkBot = y
				break
			}
		}
	}
	if boxTop < 0 || inkTop < 0 {
		t.Fatalf("box %d–%d, label ink %d–%d", boxTop, boxBot, inkTop, inkBot)
	}
	bc, ic := float32(boxTop+boxBot)/2, float32(inkTop+inkBot)/2
	if d := bc - ic; d > 2 || d < -2 {
		t.Fatalf("box centre %.1f, label centre %.1f (box %d–%d, ink %d–%d)", bc, ic, boxTop, boxBot, inkTop, inkBot)
	}
}

func ringOutset(img *image.RGBA, y, edge int) int {
	for x := 0; x < edge; x++ {
		c := img.RGBAAt(x, y)
		if int(c.B) > int(c.R)+40 { // the (blue) focus ring
			return edge - x
		}
	}
	return -1
}

func TestFocusRing_SettlesInward(t *testing.T) {
	var b widget.Clickable
	u := motionKit(t, func(u *UI, gtx layout.Context) {
		at(gtx, 40, 40, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &b, "Focus", BtnOpts{Variant: Secondary})
		})
	})
	p := newPix(t, 260, 120)
	var x routed
	p.frame(t, u, &x)
	x.r.MoveFocus(key.FocusForward)
	first := ringOutset(p.frame(t, u, &x), 56, 40)
	x.advance(400 * time.Millisecond)
	settled := ringOutset(p.frame(t, u, &x), 56, 40)
	if first < 6 || settled < 2 || settled > 5 {
		t.Fatalf("ring outset: %d dp when focused, %d dp after 400 ms (want ≥ 6, then 3±2)", first, settled)
	}
}

func TestGroup_HairlinesBetweenRows(t *testing.T) {
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, gtx.Dp(44))}
	}
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		at(gtx, 10, 10, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = 280
			return u.group(gtx, row, row, row)
		})
	})
	p := newPix(t, 300, 160)
	var x routed
	img := p.frame(t, u, &x)
	lines, in := 0, false
	for y := 12; y < 150; y++ {
		s := nearColour(img.RGBAAt(150, y), colSeparator, 4) && !nearColour(img.RGBAAt(150, y), colSurface, 2)
		if s && !in {
			lines++
		}
		in = s
	}
	if lines != 2 {
		t.Fatalf("%d hairlines between 3 rows, want 2", lines)
	}
}

func TestButton_CapsuleHeights(t *testing.T) {
	var s, r, l widget.Clickable
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		gtx.Constraints.Max.X = 180 // wide buttons: the probe column misses the label
		at(gtx, 20, 10, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &s, "Small", BtnOpts{Small: true, Wide: true})
		})
		at(gtx, 20, 60, func(gtx layout.Context) layout.Dimensions { return u.button(gtx, &r, "Regular", BtnOpts{Wide: true}) })
		at(gtx, 20, 110, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &l, "Large", BtnOpts{Large: true, Wide: true})
		})
	})
	p := newPix(t, 220, 170)
	var x routed
	img := p.frame(t, u, &x)
	run := func(y0, y1 int) int {
		n := 0
		for y := y0; y < y1; y++ {
			if nearColour(img.RGBAAt(44, y), colAccent, 6) {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		name   string
		y0, y1 int
		want   int
	}{{"small", 0, 55, 28}, {"regular", 55, 105, 32}, {"large", 105, 170, 40}} {
		if h := run(c.y0, c.y1); h < c.want-1 || h > c.want+1 {
			t.Errorf("%s button is %d px tall, want %d", c.name, h, c.want)
		}
	}
	if bd, ok := boundsOf(&x, "Small"); !ok || bd.Dy() < 32 {
		t.Errorf("small button's hit area %v, want ≥ 32 tall", bd)
	}
}

func badgeWidth(img *image.RGBA, y int) int {
	n := 0
	for x := 0; x < img.Bounds().Dx(); x++ {
		if nearColour(img.RGBAAt(x, y), colBadge, 30) {
			n++
		}
	}
	return n
}

func TestBadge_PopsOnChange(t *testing.T) {
	n := 1
	u := motionKit(t, func(u *UI, gtx layout.Context) {
		at(gtx, 20, 20, func(gtx layout.Context) layout.Dimensions {
			return u.badge(gtx, n, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(24, 24)}
			})
		})
	})
	p := newPix(t, 100, 70)
	var x routed
	p.frame(t, u, &x)
	n = 2
	p.frame(t, u, &x)
	x.advance(50 * time.Millisecond)
	popped := badgeWidth(p.frame(t, u, &x), 22)
	x.advance(900 * time.Millisecond)
	rest := badgeWidth(p.frame(t, u, &x), 22)
	if popped <= rest || rest == 0 {
		t.Fatalf("badge width: %d px 50 ms after the change, %d at rest", popped, rest)
	}
}
