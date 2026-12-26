package gui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// Digital zoom on the live picture (spec "Stage 7c: Quick paths"): the
// wheel zooms toward the pointer (1–4×), a drag pans, + − 0 from the
// keyboard; a locator shows the visible part for a moment after a change.

const (
	zoomMax  = 4
	zoomStep = 1.25
	zoomShow = 1500 * time.Millisecond // the locator stays this long after a change
)

// zoomState is the camera view's digital zoom.
type zoomState struct {
	tl, tcx, tcy float32 // the target level (0: 1×) and centre: the frame point at the picture's centre (0–1)
	lv, cx, cy   spring  // where they are
	loc          fade
	locV         float32         // the locator's visibility last frame (tests)
	dest         image.Rectangle // where the frame was drawn last frame (tests)
	changed      time.Time
	tag          bool // the video's wheel and drag handler
	press        f32.Point
	pressed      bool
	panned       bool       // the press became a pan: its click doesn't count
	panFrom      [2]float32 // the centre when the press began
	wheelAcc     float32    // small (touchpad) scroll, until it makes a step
}

func (z *zoomState) level() float32 {
	if z.tl == 0 {
		return 1
	}
	return z.tl
}

func (z *zoomState) centre() (float32, float32) {
	if z.tl == 0 {
		return 0.5, 0.5
	}
	return z.tcx, z.tcy
}

func (z *zoomState) reset() { *z = zoomState{} }

// clampCentre keeps a centre where the frame still covers the picture.
func clampCentre(level, c float32) float32 {
	half := 0.5 / level
	return min(max(c, half), 1-half)
}

// zoomRect is where the frame is drawn for a zoom level and centre (the
// frame point at the picture's centre, 0–1), so the picture is covered.
func zoomRect(pic image.Rectangle, level, cx, cy float32) image.Rectangle {
	level = max(level, 1)
	w, h := float32(pic.Dx())*level, float32(pic.Dy())*level
	cx, cy = clampCentre(level, cx), clampCentre(level, cy)
	mx := float32(pic.Min.X) + float32(pic.Dx())/2 - cx*w
	my := float32(pic.Min.Y) + float32(pic.Dy())/2 - cy*h
	return image.Rect(int(math.Round(float64(mx))), int(math.Round(float64(my))), int(math.Round(float64(mx+w))), int(math.Round(float64(my+h))))
}

// zoomAt zooms by factor toward p, keeping the frame point under p where
// it is; it returns the new level and centre.
func zoomAt(pic image.Rectangle, level, cx, cy float32, p f32.Point, factor float32) (float32, float32, float32) {
	r := zoomRect(pic, level, cx, cy)
	fx := (p.X - float32(r.Min.X)) / float32(r.Dx())
	fy := (p.Y - float32(r.Min.Y)) / float32(r.Dy())
	nl := min(max(level*factor, 1), zoomMax)
	if nl < 1.001 {
		return 1, 0.5, 0.5
	}
	w, h := float32(pic.Dx())*nl, float32(pic.Dy())*nl
	ncx := (float32(pic.Min.X) + float32(pic.Dx())/2 - (p.X - fx*w)) / w
	ncy := (float32(pic.Min.Y) + float32(pic.Dy())/2 - (p.Y - fy*h)) / h
	return nl, clampCentre(nl, ncx), clampCentre(nl, ncy)
}

// zoomBy zooms the camera view by factor toward p (video-area coordinates).
func (u *UI) zoomBy(factor float32, p f32.Point) {
	z := &u.cam.zoom
	pic := u.cam.picRect
	if pic.Empty() || u.camFeed == nil || u.camFeed.Frame() == nil {
		return
	}
	cx, cy := z.centre()
	l, ncx, ncy := zoomAt(pic, z.level(), cx, cy, p, factor)
	z.tl, z.tcx, z.tcy, z.changed = l, ncx, ncy, u.d.Now()
	u.redraw()
}

func (u *UI) zoomCentre() f32.Point {
	c := u.cam.picRect.Min.Add(u.cam.picRect.Max).Div(2)
	return f32.Pt(float32(c.X), float32(c.Y))
}

// zoomInput takes the wheel and drags over the video (call before the
// video's click gesture: a pan's release isn't a click).
func (u *UI) zoomInput(gtx layout.Context) {
	z := &u.cam.zoom
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &z.tag, Kinds: pointer.Scroll | pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel,
			ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Scroll:
			// A wheel notch (10 px on X11, 100+ elsewhere) is one step; a
			// touchpad's small scrolls add up, 40 px a step.
			dy := e.Scroll.Y
			steps := 0
			switch {
			case dy <= -10:
				steps, z.wheelAcc = 1, 0
			case dy >= 10:
				steps, z.wheelAcc = -1, 0
			default:
				z.wheelAcc += dy
				for z.wheelAcc <= -40 {
					steps++
					z.wheelAcc += 40
				}
				for z.wheelAcc >= 40 {
					steps--
					z.wheelAcc -= 40
				}
			}
			if steps != 0 {
				u.zoomBy(float32(math.Pow(zoomStep, float64(steps))), e.Position)
			}
		case pointer.Press:
			if e.Buttons.Contain(pointer.ButtonPrimary) {
				cx, cy := z.centre()
				z.press, z.pressed, z.panned, z.panFrom = e.Position, true, false, [2]float32{cx, cy}
			}
		case pointer.Drag:
			if !z.pressed || z.level() <= 1 {
				continue
			}
			d := e.Position.Sub(z.press)
			if !z.panned && d.X*d.X+d.Y*d.Y > float32(gtx.Dp(4)*gtx.Dp(4)) {
				z.panned = true
			}
			if z.panned {
				pic, l := u.cam.picRect, z.level()
				z.tcx = clampCentre(l, z.panFrom[0]-d.X/(float32(pic.Dx())*l))
				z.tcy = clampCentre(l, z.panFrom[1]-d.Y/(float32(pic.Dy())*l))
				z.changed = u.d.Now()
				u.redraw()
			}
		case pointer.Release, pointer.Cancel:
			z.pressed = false
		}
	}
}

// addZoomHandler registers the zoom's handler in the current area: the
// video's click area, so both see the same presses (Gio stops at the first
// sibling area that is hit).
func (u *UI) addZoomHandler(gtx layout.Context) {
	event.Op(gtx.Ops, &u.cam.zoom.tag)
	if u.cam.zoom.level() > 1 {
		pointer.CursorGrab.Add(gtx.Ops)
	}
}

// zoomKeys: + (or =) zooms in, - out, 0 back to the whole picture.
func (u *UI) zoomKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: "+", Optional: key.ModShift}, key.Filter{Name: "=", Optional: key.ModShift},
			key.Filter{Name: "-"}, key.Filter{Name: "0"})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || !u.singleKeysOn() {
			continue
		}
		switch e.Name {
		case "+", "=":
			u.zoomBy(zoomStep, u.zoomCentre())
		case "-":
			u.zoomBy(1/zoomStep, u.zoomCentre())
		case "0":
			z := &u.cam.zoom
			z.tl, z.tcx, z.tcy, z.changed = 1, 0.5, 0.5, u.d.Now()
			u.redraw()
		}
	}
}

// zoomFrame draws the live frame through the zoom into box (the picture's
// area), clipped to the picture.
func (u *UI) zoomFrame(gtx layout.Context, src paint.ImageOp, frame, box image.Rectangle) {
	z := &u.cam.zoom
	reduce := u.reduceMotion()
	cx, cy := z.centre()
	for _, s := range []struct {
		sp *spring
		v  float32
	}{{&z.lv, z.level()}, {&z.cx, cx}, {&z.cy, cy}} {
		s.sp.set(s.v) // the first set takes its value at once
	}
	l := z.lv.value(gtx, springSnappy, reduce)
	acx, acy := z.cx.value(gtx, springSnappy, reduce), z.cy.value(gtx, springSnappy, reduce)
	pic := containRect(frame.Size(), box.Size()).Add(box.Min)
	r := pic
	if l > 1.0005 {
		r = zoomRect(pic, l, acx, acy)
	}
	z.dest = r
	defer clip.Rect(pic).Push(gtx.Ops).Pop()
	defer op.Offset(r.Min).Push(gtx.Ops).Pop()
	g := gtx
	g.Constraints = layout.Exact(r.Size())
	widget.Image{Src: src, Fit: widget.Fill}.Layout(g)
}

// layoutLocator shows the visible part of the frame and the level at the
// bottom left for a moment after a zoom change.
func (u *UI) layoutLocator(gtx layout.Context, area image.Point, src paint.ImageOp) {
	z := &u.cam.zoom
	c := &u.cam
	now := u.d.Now()
	show := z.level() > 1 && now.Sub(z.changed) < zoomShow
	z.loc.set(show, gtx.Now)
	v := z.loc.value(gtx, 200*time.Millisecond, u.reduceMotion())
	z.locV = v
	if show {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(z.changed.Add(zoomShow).Sub(now))})
	}
	pic := c.picRect
	if v <= 0 || pic.Empty() || z.dest.Empty() {
		return
	}
	mg, in := gtx.Dp(gap3), gtx.Dp(4)
	mw := gtx.Dp(96)
	mh := mw * pic.Dy() / max(pic.Dx(), 1)
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints.Min = image.Point{}
	ld := layout.Inset{Left: gap2, Right: gap2}.Layout(g, u.text(tsCaption, rgb(0xFFFFFF), fmt.Sprintf("%.1f×", z.level())).Layout)
	lc := m.Stop()
	size := image.Pt(in+mw+ld.Size.X+in, in+mh+in)
	bottom := area.Y - mg
	if !c.capBar.Empty() {
		bottom = c.capBar.Min.Y - mg
	}
	at := image.Pt(mg, bottom-size.Y)
	defer op.Offset(at).Push(gtx.Ops).Pop()
	defer paint.PushOpacity(gtx.Ops, v).Pop()
	paint.FillShape(gtx.Ops, colorAlpha(videoTint, 225), clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(10)).Op(gtx.Ops))
	mini := image.Rect(in, in, in+mw, in+mh)
	{
		st := clip.UniformRRect(mini, gtx.Dp(4)).Push(gtx.Ops)
		off := op.Offset(mini.Min).Push(gtx.Ops)
		mgtx := gtx
		mgtx.Constraints = layout.Exact(mini.Size())
		widget.Image{Src: src, Fit: widget.Fill}.Layout(mgtx)
		off.Pop()
		st.Pop()
	}
	// The visible part: the picture's place within the zoomed frame.
	d := z.dest
	fx0 := float32(pic.Min.X-d.Min.X) / float32(d.Dx())
	fy0 := float32(pic.Min.Y-d.Min.Y) / float32(d.Dy())
	fx1 := float32(pic.Max.X-d.Min.X) / float32(d.Dx())
	fy1 := float32(pic.Max.Y-d.Min.Y) / float32(d.Dy())
	vr := image.Rect(in+int(fx0*float32(mw)), in+int(fy0*float32(mh)), in+int(fx1*float32(mw)), in+int(fy1*float32(mh)))
	paint.FillShape(gtx.Ops, rgb(0xFFFFFF), clip.Stroke{Path: clip.UniformRRect(vr, gtx.Dp(2)).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(2)))}.Op())
	lo := op.Offset(image.Pt(in+mw, (size.Y-ld.Size.Y)/2)).Push(gtx.Ops)
	lc.Add(gtx.Ops)
	lo.Pop()
}
