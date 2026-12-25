package gui

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// layoutNoFFmpeg: FFmpeg missing (Task 7 fills this in).
func (u *UI) layoutNoFFmpeg(gtx layout.Context) {
	layout.Center.Layout(gtx, u.label(unit.Sp(15), colError, "FFmpeg is needed to show video").Layout)
}
