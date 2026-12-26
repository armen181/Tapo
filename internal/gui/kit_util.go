package gui

import (
	"image"

	"image/color"

	"gioui.org/f32"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// fill paints the whole area.
func fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

// layoutAt lays w out with its top left at pt.
func layoutAt(gtx layout.Context, pt image.Point, w layout.Widget) layout.Dimensions {
	defer op.Offset(pt).Push(gtx.Ops).Pop()
	return w(gtx)
}

// appMark is the app's icon: a rounded square with an accent gradient and
// a white camera.
func appMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	d := gtx.Dp(size)
	r := d * 9 / 40
	rect := image.Rectangle{Max: image.Pt(d, d)}
	st := clip.UniformRRect(rect, r).Push(gtx.Ops)
	top := lerpColor(colAccent, rgb(0xFFFFFF), 0.28)
	paint.LinearGradientOp{Stop1: f32.Pt(0, 0), Color1: top, Stop2: f32.Pt(0, float32(d)), Color2: colAccent}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	in := d * 9 / 40
	off := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
	drawIcon(gtx, icCamera, d-2*in, appMarkGlyph(), true)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(d, d)}
}

// lazy is m[k], made (zero, with a new map if needed) on first use.
func lazy[K comparable, V any](m *map[K]*V, k K) *V {
	if *m == nil {
		*m = map[K]*V{}
	}
	v, ok := (*m)[k]
	if !ok {
		v = new(V)
		(*m)[k] = v
	}
	return v
}

// unitPx converts pixels to dp.
func unitPx(gtx layout.Context, px int) unit.Dp { return unit.Dp(float32(px) / gtx.Metric.PxPerDp) }

// capsuleR is the corner radius (in dp) that makes a box h pixels tall a capsule.
func capsuleR(gtx layout.Context, h int) unit.Dp { return unit.Dp(float32(h) / 2 / gtx.Metric.PxPerDp) }

// hairline is a 1 dp line, at least one pixel.
func hairline(gtx layout.Context) int { return max(1, gtx.Dp(1)) }

func clamp01(v float32) float32 { return min(max(v, 0), 1) }

// strictKit makes kit misuse (an icon button without a tooltip, a status
// without an icon) panic; tests turn it on.
var strictKit bool
