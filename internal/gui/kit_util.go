package gui

import (
	"image"
	"image/color"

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

// appMark is the app's round mark: a camera on the accent colour.
func appMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	d := gtx.Dp(size)
	paint.FillShape(gtx.Ops, colAccent, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
	in := d / 4
	off := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(d-2*in, d-2*in))
	icCamera.Layout(gtx, colOnAccent)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(d, d)}
}

// ghostPill is the floating pill that follows a drag.
func (u *UI) ghostPill(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: gap2, Bottom: gap2, Left: gap3, Right: gap3}.Layout(gtx, w)
	c := m.Stop()
	rect := image.Rectangle{Max: d.Size}
	paint.FillShape(gtx.Ops, colorAlpha(colControlPressed, 0xF0), clip.UniformRRect(rect, gtx.Dp(rButton)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colAccent, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(rButton)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	c.Add(gtx.Ops)
	return d
}
