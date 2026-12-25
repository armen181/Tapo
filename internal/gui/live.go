package gui

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

// liveView holds the Live screen's header widgets.
type liveView struct {
	view    Segmented
	refresh widget.Clickable
}

// camStatus is a camera's status for tiles and lists: Live while playing,
// Offline (since when) when the relay said so; false while unknown.
func camStatus(f Feed, now time.Time) (Status, bool) {
	if f.Status().State == video.Playing {
		return Status{Label: "Live", Icon: icOnline, Color: colLive}, true
	}
	a, at := f.Availability()
	if a != video.Offline {
		return Status{}, false
	}
	label := "Offline"
	if !at.IsZero() {
		y1, m1, d1 := at.Date()
		y2, m2, d2 := now.Date()
		if y1 == y2 && m1 == m2 && d1 == d2 {
			label += " · since " + at.Format("15:04")
		} else {
			label += " · since " + at.Format("Mon 2 Jan")
		}
	}
	return Status{Label: label, Icon: icOffline, Color: colOffline}, true
}

// liveSummary is "10 cameras · 8 online".
func liveSummary(cams []tapo.Device, online func(tapo.Device) bool) string {
	n := 0
	for _, d := range cams {
		if online(d) {
			n++
		}
	}
	noun := "cameras"
	if len(cams) == 1 {
		noun = "camera"
	}
	return fmt.Sprintf("%d %s · %d online", len(cams), noun, n)
}

// liveSummaryNow counts cameras not known to be offline.
func (u *UI) liveSummaryNow() string {
	return liveSummary(u.d.Account.Cameras(), func(d tapo.Device) bool {
		a, _ := u.d.Feeds.Get(d, relay.QualitySD).Availability()
		return a != video.Offline
	})
}

// pickLiveView switches between the camera tiles (0) and the grid (1).
func (u *UI) pickLiveView(i int) {
	if i == 1 {
		u.ShowGrid()
	} else {
		u.ShowCameras()
	}
}

// screenPad is the content padding for a width.
func screenPad(w unit.Dp) unit.Dp {
	if widthClass(w) == WCompact {
		return gap4
	}
	return gap6
}

// liveHeader is the Live title, the camera summary, the Cameras/Grid
// switch, the grid's layout switch (grid view) and Refresh.
func (u *UI) liveHeader(gtx layout.Context, extra layout.Widget) layout.Dimensions {
	if u.live.refresh.Clicked(gtx) {
		u.refreshNow()
	}
	w := widthDp(gtx)
	pad := screenPad(w)
	sel := 0
	if u.screen == ScreenGrid {
		sel = 1
	}
	title := tsTitle
	if widthClass(w) >= WExpanded {
		title = tsDisplay
	}
	return layout.Inset{Top: pad, Left: pad, Right: pad, Bottom: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.notice == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.noticeCard(gtx, u.notice) })
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.text(title, colText, "Live").Layout),
							layout.Rigid(u.text(tsBody, colTextMuted, u.liveSummaryNow()).Layout),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if extra == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: gap2}.Layout(gtx, extra)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						labels := []string{"Cameras", "Grid"}
						if widthClass(w) == WCompact {
							labels = []string{"", ""}
						}
						d, p := u.segmented(gtx, &u.live.view, labels, []*widget.Icon{icList, icGrid}, sel)
						if p >= 0 && p != sel {
							u.pickLiveView(p)
						}
						return d
					}),
					layout.Rigid(layout.Spacer{Width: gap1}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.iconBtn(gtx, &u.live.refresh, icRefresh, "Refresh cameras", IconOpts{Side: TipLeft})
					}),
				)
			}),
		)
	})
}

// refreshNow fetches the device list again and restarts the picture
// refresher.
func (u *UI) refreshNow() {
	u.lastList = time.Time{}
	u.refreshList()
	if u.d.Refresher != nil && u.screen == ScreenCameras {
		u.d.Refresher.Start(u.d.Account.Cameras())
	}
	u.toastFor("Refreshing cameras…", 2*time.Second)
}

// noticeCard is an informational card with a warning icon.
func (u *UI) noticeCard(gtx layout.Context, msg string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(gap3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
					return icWarning.Layout(gtx, colWarn)
				}),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsBody, colTextMuted, msg)
					l.MaxLines, l.Alignment = 4, text.Start
					return l.Layout(gtx)
				}),
			)
		})
	})
}

// layoutCameras is the Live screen's camera view: header, recent events
// and the camera tiles.
func (u *UI) layoutCameras(gtx layout.Context) layout.Dimensions {
	if u.d.Now().Sub(u.lastList) >= listEvery {
		u.refreshList()
	}
	// Redraw now and then: "Updated … ago" moves on, the list is re-fetched.
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(30 * time.Second)})
	cams := u.d.Account.Cameras()
	for _, d := range cams {
		if u.cardButton(d.DeviceID).Clicked(gtx) {
			u.OpenCamera(d.DeviceID)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	w := widthDp(gtx)
	pad := screenPad(w)
	gap := gap4
	if widthClass(w) == WCompact {
		gap = gap3
	}
	cols := tileColumns(w - 2*pad)
	u.tileKeys(gtx, cams, cols)
	strip := u.recentVisible(gtx)
	u.recent.drawn = false
	rows := (len(cams) + cols - 1) / cols
	head := 1
	if strip {
		head = 2
	}
	u.camList.Axis = layout.Vertical
	if len(cams) == 0 {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.liveHeader(gtx, nil) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return u.emptyState(gtx, icCamera, "No cameras on this account", "Cameras you add in the Tapo app appear here.", nil, "")
			}),
		)
	}
	u.tileRows = head
	return material.List(u.th, &u.camList).Layout(gtx, rows+head, func(gtx layout.Context, i int) layout.Dimensions {
		switch {
		case i == 0:
			return u.liveHeader(gtx, nil)
		case i == 1 && strip:
			return layout.Inset{Left: pad, Right: pad, Bottom: gap6}.Layout(gtx, u.layoutRecent)
		}
		start := (i - head) * cols
		children := make([]layout.FlexChild, 0, 2*cols)
		for c := 0; c < cols; c++ {
			if c > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: gap}.Layout))
			}
			idx := start + c
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if idx >= len(cams) {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				return u.cameraTile(gtx, cams[idx])
			}))
		}
		return layout.Inset{Left: pad, Right: pad, Bottom: gap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, children...)
		})
	})
}

// tileKeys moves the focus between tiles with the arrow keys.
func (u *UI) tileKeys(gtx layout.Context, cams []tapo.Device, cols int) {
	for i, d := range cams {
		b := u.cardButton(d.DeviceID)
		for {
			ev, ok := gtx.Event(
				key.Filter{Focus: b, Name: key.NameLeftArrow}, key.Filter{Focus: b, Name: key.NameRightArrow},
				key.Filter{Focus: b, Name: key.NameUpArrow}, key.Filter{Focus: b, Name: key.NameDownArrow},
			)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			next := map[key.Name]int{key.NameLeftArrow: i - 1, key.NameRightArrow: i + 1, key.NameUpArrow: i - cols, key.NameDownArrow: i + cols}[e.Name]
			if next < 0 || next >= len(cams) {
				continue
			}
			u.kbd = true
			gtx.Execute(key.FocusCmd{Tag: u.cardButton(cams[next].DeviceID)})
			u.camList.ScrollTo(u.tileRows + next/cols)
		}
	}
}

// cameraTile is a 16:9 picture edge to edge with the name, the status and
// the picture's age on a scrim.
func (u *UI) cameraTile(gtx layout.Context, d tapo.Device) layout.Dimensions {
	btn := u.cardButton(d.DeviceID)
	feed := u.d.Feeds.Get(d, relay.QualitySD)
	st, hasStatus := camStatus(feed, u.d.Now())
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semanticButton(gtx, d.Name())
		w := gtx.Constraints.Max.X
		size := image.Pt(w, w*9/16)
		r := gtx.Dp(rCard)
		cl := clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, colSurface2, clip.Rect{Max: size}.Op())
		pg := gtx
		pg.Constraints = layout.Exact(size)
		u.thumbnail(pg, d, feed)
		if hasStatus && st.Color == colOffline {
			paint.FillShape(gtx.Ops, color.NRGBA{A: 0x80}, clip.Rect{Max: size}.Op())
		}
		// The scrim behind the text, then the text.
		top := size.Y * 45 / 100
		paint.LinearGradientOp{Stop1: f32.Pt(0, float32(top)), Color1: color.NRGBA{}, Stop2: f32.Pt(0, float32(size.Y)), Color2: color.NRGBA{A: uint8(255 * scrimAlpha)}}.Add(gtx.Ops)
		sc := clip.Rect{Min: image.Pt(0, top), Max: size}.Push(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		sc.Pop()
		tg := gtx
		tg.Constraints = layout.Constraints{Max: image.Pt(size.X-2*gtx.Dp(gap3), size.Y)}
		m := op.Record(gtx.Ops)
		td := layout.Flex{Axis: layout.Vertical}.Layout(tg,
			layout.Rigid(u.text(tsSubtitle, colText, d.Name()).Layout),
			layout.Rigid(layout.Spacer{Height: gap1}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !hasStatus {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.statusChip(gtx, st) })
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						at := feed.ThumbTime()
						if at.IsZero() {
							return layout.Dimensions{}
						}
						return u.text(tsCaption, colTextMuted, "Updated "+humanAgo(u.d.Now().Sub(at))).Layout(gtx)
					}),
				)
			}),
		)
		c := m.Stop()
		to := op.Offset(image.Pt(gtx.Dp(gap3), size.Y-td.Size.Y-gtx.Dp(gap3))).Push(gtx.Ops)
		c.Add(gtx.Ops)
		to.Pop()
		cl.Pop()
		if btn.Hovered() {
			paint.FillShape(gtx.Ops, colOutlineStrong, clip.Stroke{Path: clip.UniformRRect(image.Rectangle{Max: size}, r).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		}
		u.focusRing(gtx, btn, size, rCard)
		return layout.Dimensions{Size: size}
	})
}
