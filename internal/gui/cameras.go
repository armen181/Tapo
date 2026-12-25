package gui

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// layoutCameras: the camera list (Task 5 fills this in).
func (u *UI) layoutCameras(gtx layout.Context) layout.Dimensions {
	return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "Cameras").Layout)
}
