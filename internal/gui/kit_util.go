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
