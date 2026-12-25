package gui

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// layoutCamera: one camera (Task 5 fills this in).
func (u *UI) layoutCamera(gtx layout.Context) layout.Dimensions {
	return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "Camera").Layout)
}

func (u *UI) layoutCameraBar(gtx layout.Context) layout.Dimensions {
	return u.bar.frame(gtx, u.label(unit.Sp(18), colText, "Camera").Layout)
}
