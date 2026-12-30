package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// liveView holds the Live screen's header widgets.
type liveView struct {
	search      widget.Editor // filters the tiles and the sidebar's cameras
	searchBtn   widget.Clickable
	clearSearch widget.Clickable
	searchOpen  bool // the narrow layout's search row is shown
	focusSearch bool // move the focus to the search at the next frame
	view        Segmented
	refresh     widget.Clickable
	spin        bool      // the refresh glyph turns (a refresh the user asked for)
	spinUntil   time.Time // at least one turn
	spinAngle   float32   // last frame (tests)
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
		label += " · " + sinceLabel(at, now)
	}
	return Status{Label: label, Icon: icOffline, Color: colOffline}, true
}

// sinceLabel is "since 18:30" today, else "since Fri 25 Dec".
func sinceLabel(at, now time.Time) string {
	y1, m1, d1 := at.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return "since " + at.Format("15:04")
	}
	return "since " + at.Format("Mon 2 Jan")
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
	u.live.view.IconOnly = w < 800
	tiles := u.screen == ScreenCameras
	wideSearch := tiles && w >= 700
	if u.live.searchBtn.Clicked(gtx) {
		u.live.searchOpen = !u.live.searchOpen
		if u.live.searchOpen {
			u.live.focusSearch = true
		} else {
			u.live.search.SetText("")
		}
	}
	searchRow := tiles && !wideSearch && (u.live.searchOpen || u.live.search.Text() != "")
	field := func(gtx layout.Context) layout.Dimensions {
		if u.live.focusSearch {
			u.live.focusSearch = false
			u.focusTo(gtx, &u.live.search)
		}
		return u.textField(gtx, &u.live.search, "Search cameras", FieldOpts{Leading: icSearch})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.toolbar(gtx, Toolbar{Title: "Live", Subtitle: u.liveSummaryNow(), Trailing: func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case wideSearch:
							gtx.Constraints.Max.X = gtx.Dp(200)
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Inset{Right: gap2}.Layout(gtx, field)
						case tiles:
							return layout.Inset{Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.iconBtn(gtx, &u.live.searchBtn, icSearch, "Search cameras", IconOpts{Toggled: searchRow})
							})
						}
						return layout.Dimensions{}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if extra == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: gap2}.Layout(gtx, extra)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d, p := u.segmented(gtx, &u.live.view, []string{"Cameras", "Grid"}, []*Icon{icList, icGrid}, sel)
						if p >= 0 {
							u.pickLiveView(p)
						}
						return d
					}),
					layout.Rigid(layout.Spacer{Width: gap1}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						o := IconOpts{Side: TipLeft}
						if lv := &u.live; lv.spin {
							now := u.d.Now()
							if !u.listing && !now.Before(lv.spinUntil) || u.reduceMotion() {
								lv.spin = false
							} else {
								o.Spin = float32(2 * math.Pi * float64(now.UnixMilli()%1000) / 1000)
								lv.spinAngle = o.Spin
								u.loop(gtx)
							}
						}
						return u.iconBtn(gtx, &u.live.refresh, icRefresh, "Refresh cameras", o)
					}),
				)
			}})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !searchRow {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: pad, Right: pad, Bottom: gap3}.Layout(gtx, field)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if u.notice == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: pad, Right: pad, Bottom: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.noticeCard(gtx, u.notice) })
		}),
	)
}

// searchKeys gives the camera search its Esc before the window does: the
// first clears it, the second leaves it. Ctrl+F (shellKeys) comes here.
func (u *UI) searchKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &u.live.search, Name: key.NameEscape})
		if !ok {
			return
		}
		if e, ok := ev.(key.Event); !ok || e.State != key.Press {
			continue
		}
		if u.live.search.Text() != "" {
			u.live.search.SetText("")
		} else {
			u.live.searchOpen = false
			gtx.Execute(key.FocusCmd{})
		}
	}
}

// findCamera opens the camera search (Ctrl+F).
func (u *UI) findCamera() {
	if u.screen != ScreenCameras {
		u.ShowCameras()
	}
	u.live.searchOpen, u.live.focusSearch = true, true
	u.redraw()
}

// refreshNow fetches the device list again and restarts the picture
// refresher.
func (u *UI) refreshNow() {
	u.lastList = time.Time{}
	u.refreshList()
	if u.d.Refresher != nil && u.screen == ScreenCameras {
		u.d.Refresher.Start(u.d.Account.Cameras())
	}
	// The button's glyph turns while the list refreshes (at least one turn).
	u.live.spin, u.live.spinUntil = true, u.d.Now().Add(time.Second)
	u.redraw()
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
					l := u.text(tsBody, colTextSecondary, msg)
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
			u.openCameraFrom(d.DeviceID)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	w := widthDp(gtx)
	pad := screenPad(w)
	gap := gap4
	if widthClass(w) == WCompact {
		gap = gap3
	}
	if u.live.clearSearch.Clicked(gtx) {
		u.live.search.SetText("")
	}
	all := cams
	cams = make([]tapo.Device, 0, len(all))
	for _, d := range all {
		if u.cameraMatches(d.Name()) {
			cams = append(cams, d)
		}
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
				if len(all) > 0 {
					q := strings.TrimSpace(u.live.search.Text())
					return u.emptyState(gtx, icSearch, "No cameras match “"+q+"”", "Check the spelling, or clear the search.", &u.live.clearSearch, "Clear search")
				}
				return u.emptyState(gtx, icCamera, "No cameras on this account", "Cameras you add in the Tapo app appear here.", nil, "")
			}),
		)
	}
	head-- // the header is pinned above the list
	u.tileRows = head
	headH := 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := u.liveHeader(gtx, nil)
			headH = d.Size.Y
			return d
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			d := u.liveTiles(gtx, cams, rows, head, cols, strip, pad, gap)
			u.scrollEdge(gtx, 0, u.camList.Position.First > 0 || u.camList.Position.Offset > 0)
			_ = headH
			return d
		}),
	)
}

// liveTiles is the scrolling part of Live: the recent strip and the tiles.
func (u *UI) liveTiles(gtx layout.Context, cams []tapo.Device, rows, head, cols int, strip bool, pad, gap unit.Dp) layout.Dimensions {
	return u.scrollList(gtx, &u.camList, rows+head, func(gtx layout.Context, i int) layout.Dimensions {
		if i == 0 && strip {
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
		if !gtx.Focused(b) { // only the focused tile gets arrow keys
			continue
		}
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
			u.focusTo(gtx, u.cardButton(cams[next].DeviceID))
			if next/cols != i/cols {
				ensureVisible(&u.camList, u.tileRows+next/cols, u.scrollOf(&u.camList).view)
			}
		}
	}
}

// cameraTile is a camera's latest picture (cross-fading to a new one,
// greyscale while offline, shimmering while it loads) with its name and
// status on a glass pill. Hover lifts it; right-click gives its menu.
func (u *UI) cameraTile(gtx layout.Context, d tapo.Device) layout.Dimensions {
	btn := u.cardButton(d.DeviceID)
	feed := u.d.Feeds.Get(d, relay.QualitySD)
	st, hasStatus := camStatus(feed, u.d.Now())
	offline := hasStatus && st.Color == colOffline
	a := u.anim(btn)
	w := gtx.Constraints.Max.X
	size := image.Pt(w, w*9/16)
	reduce := u.reduceMotion()
	dims := btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semanticButton(gtx, d.Name())
		if !a.Pos.init {
			a.Pos.snap(0)
		}
		if btn.Hovered() {
			a.Pos.set(1)
		} else {
			a.Pos.set(0)
		}
		lift := a.Pos.value(gtx, springSmooth, reduce)
		scale := (1 + 0.015*lift) * u.pressScale(gtx, a, btn.Pressed(), 0.985)
		m := op.Record(gtx.Ops)
		u.tileContent(gtx, d, feed, size, offline, st)
		c := m.Stop()
		if lift > 0.01 {
			opa := paint.PushOpacity(gtx.Ops, lift)
			u.shadow(gtx, size, rGroup, u.shadowMd())
			opa.Pop()
		}
		scaledCall(gtx, c, size, scale)
		u.focusRing(gtx, btn, size, rGroup)
		return layout.Dimensions{Size: size}
	})
	items, pick := u.cameraMenu(d.DeviceID)
	u.contextMenu(gtx, btn, size, func() []MenuItem { return items }, pick)
	if a.hasOrigin { // where a camera opening from this tile zooms from
		u.noteTileRect(d.DeviceID, image.Rectangle{Min: a.origin, Max: a.origin.Add(size)})
	}
	return dims
}

// tileContent is a tile's picture and pill.
func (u *UI) tileContent(gtx layout.Context, d tapo.Device, feed Feed, size image.Point, offline bool, st Status) {
	r := gtx.Dp(rGroup)
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	ts := u.tileCache(d.DeviceID)
	img := feed.Thumbnail()
	pg := gtx
	pg.Constraints = layout.Exact(size)
	switch {
	case img == nil && offline:
		paint.FillShape(gtx.Ops, colSurface, clip.Rect{Max: size}.Op())
		layout.Center.Layout(pg, func(gtx layout.Context) layout.Dimensions {
			return u.icon(gtx, icOffline, 36, colTextTertiary, false)
		})
	case img == nil:
		// Shimmer while a first picture may still come; then a still glyph
		// (a camera that never answers mustn't keep the window redrawing).
		if ts.noPicSince.IsZero() {
			ts.noPicSince = gtx.Now
		}
		if gtx.Now.Sub(ts.noPicSince) < shimmerFor {
			u.shimmer(gtx, size, rGroup)
		} else {
			paint.FillShape(gtx.Ops, colSurface, clip.Rect{Max: size}.Op())
			layout.Center.Layout(pg, func(gtx layout.Context) layout.Dimensions {
				return u.icon(gtx, icCamera, 36, colTextTertiary, false)
			})
		}
	case offline:
		src := u.grayOrColour(d.DeviceID, img)
		widget.Image{Src: src, Fit: widget.Cover, Position: layout.Center}.Layout(pg)
		paint.FillShape(gtx.Ops, color.NRGBA{A: 0x50}, clip.Rect{Max: size}.Op())
	default:
		ts.picture(img)
		if ts.pending {
			ts.pending = false
			ts.f = fade{}
			ts.f.set(true, gtx.Now)
		}
		v := float32(1)
		if ts.hasPrev {
			v = ts.f.value(gtx, 300*time.Millisecond, u.reduceMotion())
			if v >= 1 {
				ts.hasPrev = false
			}
		}
		if ts.hasPrev {
			widget.Image{Src: ts.prev, Fit: widget.Cover, Position: layout.Center}.Layout(pg)
		}
		opa := paint.PushOpacity(gtx.Ops, v)
		widget.Image{Src: ts.curOp, Fit: widget.Cover, Position: layout.Center}.Layout(pg)
		opa.Pop()
	}
	if img != nil {
		ts.noPicSince = time.Time{}
	}
	// The pill: name, then status (and the picture's age when over a
	// minute). Online only once the camera has shown a picture; nothing
	// while that isn't known.
	status, dot, dc := "", icOnline, darkPalette.Live // the pill is dark in both appearances
	switch av, _ := feed.Availability(); {
	case offline:
		status, dot, dc = st.Label, icOffline, rgb(0xD1D1D6)
	case av == video.Online:
		status = "Online"
		if at := feed.ThumbTime(); !at.IsZero() && u.d.Now().Sub(at) >= time.Minute {
			status += " · " + humanAgo(u.d.Now().Sub(at))
		}
	}
	mg := gtx.Dp(gap2)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(size.X-2*mg-gtx.Dp(20), size.Y)}
	m := op.Record(gtx.Ops)
	pd := layout.Inset{Left: 10, Right: 10, Top: 6, Bottom: 6}.Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.text(tsHeadline, rgb(0xFFFFFF), d.Name()).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if status == "" {
					return layout.Dimensions{}
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.icon(gtx, dot, 10, dc, true)
						})
					}),
					layout.Rigid(u.text(tsCaption, rgb(0xE5E5EA), status).Layout),
				)
			}),
		)
	})
	pc := m.Stop()
	at := image.Pt(mg, size.Y-mg-pd.Size.Y)
	off := op.Offset(at).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, colorAlpha(videoTint, 185), clip.UniformRRect(image.Rectangle{Max: pd.Size}, gtx.Dp(10)).Op(gtx.Ops))
	pc.Add(gtx.Ops)
	off.Pop()
}

// cameraMatches reports whether a camera's name matches the camera search
// (case-insensitive; an empty search matches all).
func (u *UI) cameraMatches(name string) bool {
	q := strings.TrimSpace(u.live.search.Text())
	return q == "" || strings.Contains(strings.ToLower(name), strings.ToLower(q))
}
