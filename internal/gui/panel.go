package gui

import (
	"context"
	"image"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"tapo-go/internal/tapo"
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
	icons := make([]*Icon, len(tabs))
	for i, t := range tabs {
		icons[i] = tabIcons[t]
	}
	size := gtx.Constraints.Max
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = size.X
			return layout.Inset{Left: gap3, Right: gap2, Top: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						c.panelSeg.IconOnly = true
						d, p := u.segmented(gtx, &c.panelSeg, labels, icons, sel)
						if p >= 0 && tabs[p] != c.panelTab {
							u.setPanelTab(tabs[p])
						}
						return d
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.iconBtn(gtx, &c.closePanel, icClose, "Close the inspector", IconOpts{Side: TipLeft})
					}),
				)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Top: gap3, Bottom: gap1}.Layout(gtx, u.text(tsTitle, colText, tabLabels[c.panelTab]).Layout)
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

// camEvents is the panel's Events tab: this camera's newest events.
type camEvents struct {
	showAll widget.Clickable // Show all in Events (this camera's)
	id      string
	items   []tapo.Event
	gen     int
	loading bool
	err     error
	rows    map[string]*widget.Clickable
	list    widget.List
	retry   widget.Clickable
}

// loadCamEvents fetches camera id's newest events for the Events tab.
func (u *UI) loadCamEvents(id string) {
	src := u.events()
	v := &u.cam.ev
	v.gen++
	v.id, v.items, v.err = id, nil, nil
	if src == nil {
		return
	}
	gen := v.gen
	v.loading = true
	u.run(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, _, err := src.List(ctx, []string{id}, time.Time{}, 10)
		return func() {
			if gen != v.gen {
				return
			}
			v.loading, v.items, v.err = false, got, err
		}
	})
}

// openCamEvent plays an event from the tab (in Events).
func (u *UI) openCamEvent(e tapo.Event) { u.OpenEvent(e) }

func (u *UI) camEventRow(id string) *widget.Clickable {
	v := &u.cam.ev
	if v.rows == nil {
		v.rows = map[string]*widget.Clickable{}
	}
	b, ok := v.rows[id]
	if !ok {
		b = new(widget.Clickable)
		v.rows[id] = b
	}
	return b
}

// layoutCamEventsTab lists the camera's newest events; a click plays one.
func (u *UI) layoutCamEventsTab(gtx layout.Context) layout.Dimensions {
	v := &u.cam.ev
	if v.id != u.cameraID {
		u.loadCamEvents(u.cameraID)
	}
	if v.retry.Clicked(gtx) {
		u.loadCamEvents(u.cameraID)
	}
	for _, e := range v.items {
		if u.camEventRow(e.ID).Clicked(gtx) {
			u.openCamEvent(e)
			return layout.Dimensions{}
		}
	}
	switch {
	case u.events() == nil:
		return u.panelNote(gtx, "Events aren't available.")
	case v.loading && len(v.items) == 0:
		return layout.Inset{Top: gap6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 28, colTextSecondary) })
		})
	case v.err != nil:
		return u.emptyState(gtx, icWarning, "Couldn't load events", friendly(v.err), &v.retry, "Try again")
	case len(v.items) == 0:
		return u.emptyState(gtx, icBell, "No events", "Nothing in the last 7 days.", nil, "")
	}
	if v.showAll.Clicked(gtx) { // this camera's events on the Events screen
		u.evs.filter, u.evs.kind, u.evs.stale = u.cameraID, 0, true
		u.ShowEvents()
		return layout.Dimensions{}
	}
	return u.scrollList(gtx, &v.list, len(v.items)+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i == len(v.items) {
			return layout.Inset{Left: gap2, Right: gap2, Top: gap2, Bottom: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &v.showAll, "Show all in Events", BtnOpts{Variant: Secondary, Small: true, Wide: true, Icon: icBell})
			})
		}
		e := v.items[i]
		return layout.Inset{Left: gap2, Right: gap2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.listRow(gtx, u.camEventRow(e.ID), false, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: gap2, Right: gap2, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.snapBox(gtx, e, 96, 54) }),
						layout.Rigid(layout.Spacer{Width: gap3}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							k := eventKind(e)
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(14), gtx.Dp(14)))
											return k.Icon.Layout(gtx, k.Color)
										}),
										layout.Rigid(layout.Spacer{Width: gap1}.Layout),
										layout.Rigid(u.text(tsCallout, colText, k.Label).Layout),
									)
								}),
								layout.Rigid(u.text(tsCaption, colTextSecondary, eventWhen(e.Time, u.d.Now())).Layout),
							)
						}),
					)
				})
			})
		})
	})
}
