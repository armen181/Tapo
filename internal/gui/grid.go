package gui

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

func (u *UI) initGrid() {}

// layoutGrid: the 2x2 grid (Task 6 fills this in).
func (u *UI) layoutGrid(gtx layout.Context) layout.Dimensions {
	return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "Grid").Layout)
}
