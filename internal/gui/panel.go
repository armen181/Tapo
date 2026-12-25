package gui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/widget"
)

// panelTabs are the panel's tabs for this camera (Pan & tilt only when it
// can move).
func (u *UI) panelTabs() []int {
	if u.ptzVisible() {
		return []int{tabControls, tabPTZ, tabEvents, tabInfo}
	}
	return []int{tabControls, tabEvents, tabInfo}
}

// layoutPanel is the camera panel: its tabs and a close button, then the
// selected tab.
func (u *UI) layoutPanel(gtx layout.Context) layout.Dimensions {
	c := &u.cam
	if c.closePanel.Clicked(gtx) {
		u.togglePanel()
	}
	tabs := u.panelTabs()
	sel := 0
	for i, t := range tabs {
		if t == c.panelTab {
			sel = i
		}
	}
	if tabs[sel] != c.panelTab {
		c.panelTab = tabs[sel] // the camera can't move: Pan & tilt isn't there
	}
	labels := make([]string, len(tabs))
	for i, t := range tabs {
		labels[i] = tabLabels[t]
	}
	size := gtx.Constraints.Max
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = size.X
			return layout.Inset{Left: gap2, Right: gap2, Top: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						d, p := u.tabs(gtx, &c.tabsW, labels, nil, sel)
						if p >= 0 && tabs[p] != c.panelTab {
							u.setPanelTab(tabs[p])
						}
						return d
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.iconBtn(gtx, &c.closePanel, icClose, "Close the panel", IconOpts{Size: 36, Side: TipLeft})
					}),
				)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			switch c.panelTab {
			case tabControls:
				return u.layoutControlsTab(gtx)
			case tabPTZ:
				return u.layoutPTZTab(gtx)
			case tabEvents:
				return u.layoutCamEventsTab(gtx)
			}
			return u.infoBody(gtx)
		}),
	)
}

// layoutPTZTab and layoutCamEventsTab are filled in by stage 7 Task 8.
func (u *UI) layoutPTZTab(gtx layout.Context) layout.Dimensions {
	return u.emptyState(gtx, icTune, "Pan & tilt", "Use the arrows on the video.", nil, "")
}

func (u *UI) layoutCamEventsTab(gtx layout.Context) layout.Dimensions {
	return u.emptyState(gtx, icBell, "Events", "", nil, "")
}

var _ widget.Clickable
