package gui

import "gioui.org/layout"

// layoutSettings is the Settings screen (filled in by stage 7 Task 10).
func (u *UI) layoutSettings(gtx layout.Context) layout.Dimensions {
	return u.emptyState(gtx, icSettings, "Settings", "", nil, "")
}
