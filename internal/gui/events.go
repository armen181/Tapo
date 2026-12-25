package gui

import (
	"context"
	"fmt"
	"image"
	"sort"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/tapo"
)

// Events lists cloud events and their pictures (internal/events.Service).
type Events interface {
	List(ctx context.Context, cameras []string, before time.Time, n int) ([]tapo.Event, time.Time, error)
	Snapshot(ctx context.Context, e tapo.Event) (image.Image, error)
}

const (
	eventPage    = 30
	maxSnapLoads = 4  // pictures downloading at once
	maxSnaps     = 80 // pictures kept by the screen
	snapRetry    = 30 * time.Second
)

type snapState struct {
	img             image.Image
	loading, failed bool
	failedAt        time.Time // a failed picture is tried again after snapRetry
	used            int       // frame it was last drawn in
}

// eventsView is the Events screen.
type eventsView struct {
	items    []tapo.Event
	ids      map[string]bool
	before   time.Time
	more     bool
	loading  bool
	stale    bool // reload on entering (new events, or an event opened from elsewhere)
	err      error
	gen      int
	filter   string // device id, "" for all cameras
	open     bool   // the camera filter list
	snaps    map[string]*snapState
	inflight int
	frameNo  int

	filterBtn, all, loadMore, retry widget.Clickable
	picks                           map[string]*widget.Clickable
	rows                            map[string]*widget.Clickable
	list, pickList                  widget.List
}

func (u *UI) events() Events {
	if u.d.Events == nil {
		return nil
	}
	return u.d.Events()
}

func (u *UI) initEvents() {
	u.evs.snaps = map[string]*snapState{}
	u.onEnter[ScreenEvents] = func() {
		u.newEvents = 0
		v := &u.evs
		if v.filter != "" && !u.knownCamera(v.filter) { // removed, or another account's
			v.filter = ""
			v.stale = true
		}
		// Back from the list's own clip, the list stays as it was.
		if u.lastScreen != ScreenEvent || v.stale || (len(v.items) == 0 && !v.loading) {
			u.reloadEvents()
		}
	}
	u.onEnter[ScreenEvent] = u.enterEvent
	u.onLeave[ScreenEvent] = u.leaveEvent
}

// ShowEvents shows the Events screen.
func (u *UI) ShowEvents() { u.setScreen(ScreenEvents) }

func (u *UI) eventCameras() []string {
	if u.evs.filter == "" {
		return nil
	}
	return []string{u.evs.filter}
}

func (u *UI) knownCamera(id string) bool {
	for _, d := range u.d.Account.Cameras() {
		if d.DeviceID == id {
			return true
		}
	}
	return false
}

// reloadEvents loads the newest events again (entering, filter change).
func (u *UI) reloadEvents() {
	v := &u.evs
	v.gen++
	v.stale = false
	v.items, v.ids, v.before, v.more, v.err = nil, map[string]bool{}, time.Time{}, false, nil
	for id, st := range v.snaps { // pictures that failed get another try
		if st.failed {
			delete(v.snaps, id)
		}
	}
	u.loadEvents()
}

// addNewestEvents puts events newer than the list on top, keeping the
// pages already loaded and the scroll position (new alerts while browsing).
func (u *UI) addNewestEvents() {
	v := &u.evs
	src := u.events()
	if src == nil {
		return
	}
	gen, cams := v.gen, u.eventCameras()
	u.run(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, _, err := src.List(ctx, cams, time.Time{}, eventPage)
		return func() {
			if gen != v.gen || err != nil {
				return
			}
			added := false
			for _, e := range got {
				if !v.ids[e.ID] {
					v.ids[e.ID] = true
					v.items = append(v.items, e)
					added = true
				}
			}
			if added {
				sort.SliceStable(v.items, func(i, j int) bool { return v.items[i].Time.After(v.items[j].Time) })
			}
		}
	})
}

func (u *UI) loadMoreEvents() {
	if u.evs.more && !u.evs.loading {
		u.loadEvents()
	}
}

func (u *UI) loadEvents() {
	v := &u.evs
	src := u.events()
	if src == nil {
		return
	}
	v.loading = true
	gen, cams, before := v.gen, u.eventCameras(), v.before
	u.run(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, next, err := src.List(ctx, cams, before, eventPage)
		return func() {
			if gen != v.gen {
				return
			}
			v.loading, v.err = false, err
			if err != nil {
				if len(v.items) > 0 { // the list stays; say why no more came
					u.toastFor("Couldn't load more events: "+friendly(err), 5*time.Second)
				}
				return
			}
			for _, e := range got {
				if !v.ids[e.ID] {
					v.ids[e.ID] = true
					v.items = append(v.items, e)
				}
			}
			v.before, v.more = next, len(got) >= eventPage
		}
	})
}

func (u *UI) setEventFilter(id string) {
	u.evs.open = false
	if u.evs.filter != id {
		u.evs.filter = id
		u.reloadEvents()
	}
}

// eventSnap is an event's picture, loading it (a few at a time) if needed.
func (u *UI) eventSnap(e tapo.Event) image.Image {
	v := &u.evs
	st := v.snaps[e.ID]
	if st == nil {
		st = &snapState{}
		v.snaps[e.ID] = st
	}
	st.used = v.frameNo
	if st.failed && u.d.Now().Sub(st.failedAt) >= snapRetry {
		st.failed = false // e.g. the network is back, or the picture uploaded
	}
	if st.img != nil || st.loading || st.failed || v.inflight >= maxSnapLoads {
		return st.img
	}
	src := u.events()
	if src == nil {
		return nil
	}
	st.loading = true
	v.inflight++
	u.run(func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		img, err := src.Snapshot(ctx, e)
		return func() {
			v.inflight--
			st.loading, st.img, st.failed = false, img, err != nil
			if st.failed {
				st.failedAt = u.d.Now()
			}
			u.trimSnaps()
		}
	})
	return nil
}

// trimSnaps forgets the pictures drawn longest ago.
func (u *UI) trimSnaps() {
	v := &u.evs
	for len(v.snaps) > maxSnaps {
		oldest, id := v.frameNo+1, ""
		for k, s := range v.snaps {
			if !s.loading && s.used < oldest {
				oldest, id = s.used, k
			}
		}
		if id == "" {
			return
		}
		delete(v.snaps, id)
		delete(u.thumbs, "event:"+id) // its decoded and converted copies too
	}
}

// dayLabel names an event's day: Today, Yesterday, else "Mon 2 Jan".
func dayLabel(t, now time.Time) string {
	y1, m1, d1 := t.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return "Today"
	}
	yy, ym, yd := now.AddDate(0, 0, -1).Date()
	if y1 == yy && m1 == ym && d1 == yd {
		return "Yesterday"
	}
	return t.Format("Mon 2 Jan")
}

type eventRow struct {
	header string
	event  *tapo.Event
}

// eventRows interleaves day headers with the events.
func eventRows(items []tapo.Event, now time.Time) []eventRow {
	var rows []eventRow
	last := ""
	for i := range items {
		if d := dayLabel(items[i].Time, now); d != last {
			rows = append(rows, eventRow{header: d})
			last = d
		}
		rows = append(rows, eventRow{event: &items[i]})
	}
	return rows
}

func fmtDur(d time.Duration) string {
	s := int(d.Round(time.Second) / time.Second)
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

func (u *UI) rowButton(id string) *widget.Clickable {
	if u.evs.rows == nil {
		u.evs.rows = map[string]*widget.Clickable{}
	}
	b, ok := u.evs.rows[id]
	if !ok {
		b = new(widget.Clickable)
		u.evs.rows[id] = b
	}
	return b
}

func (u *UI) pickBtn(id string) *widget.Clickable {
	if u.evs.picks == nil {
		u.evs.picks = map[string]*widget.Clickable{}
	}
	b, ok := u.evs.picks[id]
	if !ok {
		b = new(widget.Clickable)
		u.evs.picks[id] = b
	}
	return b
}

// layoutEvents is the Events screen: header with the camera filter, the
// events grouped by day, "Load more".
func (u *UI) layoutEvents(gtx layout.Context) layout.Dimensions {
	v := &u.evs
	v.frameNo++
	if v.filterBtn.Clicked(gtx) {
		v.open = !v.open
	}
	if v.all.Clicked(gtx) {
		u.setEventFilter("")
	}
	cams := u.d.Account.Cameras()
	for _, d := range cams {
		if u.pickBtn(d.DeviceID).Clicked(gtx) {
			u.setEventFilter(d.DeviceID)
		}
	}
	if v.loadMore.Clicked(gtx) {
		u.loadMoreEvents()
	}
	if v.retry.Clicked(gtx) {
		u.reloadEvents()
	}
	for i := range v.items {
		if u.rowButton(v.items[i].ID).Clicked(gtx) {
			u.OpenEvent(v.items[i])
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	pad := unit.Dp(24)
	if sizeClass(widthDp(gtx)) == Compact {
		pad = 12
	}
	rows := eventRows(v.items, u.d.Now())
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.eventsHeader(gtx, pad, cams) }),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			switch {
			case len(v.items) == 0 && v.loading:
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(32), gtx.Dp(32)))
					l := material.Loader(u.th)
					l.Color = colAccent
					return l.Layout(gtx)
				})
			case len(v.items) == 0 && v.err != nil:
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.label(unit.Sp(15), colTextDim, "Couldn't load events: "+friendly(v.err)).Layout),
						layout.Rigid(layout.Spacer{Height: 10}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.smallButton(gtx, &v.retry, "Try again", false) }),
					)
				})
			case len(v.items) == 0:
				return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "No events in the last 7 days").Layout)
			}
			v.list.Axis = layout.Vertical
			n := len(rows)
			if v.more {
				n++
			}
			return material.List(u.th, &v.list).Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if i == len(rows) {
						return layout.Inset{Top: 12, Bottom: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								label := "Load more"
								if v.loading {
									label = "Loading…"
								}
								return u.smallButton(gtx, &v.loadMore, label, false)
							})
						})
					}
					if r := rows[i]; r.header != "" {
						return layout.Inset{Top: 16, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							l := u.label(unit.Sp(14), colTextDim, r.header)
							l.Font.Weight = font.Medium
							return l.Layout(gtx)
						})
					}
					return u.eventRowView(gtx, *rows[i].event)
				})
			})
		}),
	)
	if v.open {
		u.layoutEventFilter(gtx, cams)
	}
	return layout.Dimensions{Size: gtx.Constraints.Max}
}

func (u *UI) filterLabel(cams []tapo.Device) string {
	for _, d := range cams {
		if d.DeviceID == u.evs.filter {
			return d.Name()
		}
	}
	return "All cameras"
}

func (u *UI) eventsHeader(gtx layout.Context, pad unit.Dp, cams []tapo.Device) layout.Dimensions {
	return layout.Inset{Top: pad, Left: pad, Right: pad, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(unit.Sp(22), colText, "Events")
				l.Font.Weight = font.Bold
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.evs.filterBtn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					pointer.CursorPointer.Add(gtx.Ops)
					return panel(gtx, rgb(0x23272E), 16, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 14, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(u.label(unit.Sp(14), colText, u.filterLabel(cams)).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
									return icDropDown.Layout(gtx, colTextDim)
								}),
							)
						})
					})
				})
			}),
		)
	})
}

// layoutEventFilter is the camera list under the filter button.
func (u *UI) layoutEventFilter(gtx layout.Context, cams []tapo.Device) {
	w := gtx.Dp(240)
	at := image.Pt(gtx.Constraints.Max.X-w-gtx.Dp(16), gtx.Dp(64))
	c := gtx
	c.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y*6/10)}
	layoutAt(c, at, func(gtx layout.Context) layout.Dimensions {
		return panel(gtx, colSurfaceHover, 10, func(gtx layout.Context) layout.Dimensions {
			u.evs.pickList.Axis = layout.Vertical
			return material.List(u.th, &u.evs.pickList).Layout(gtx, len(cams)+1, func(gtx layout.Context, i int) layout.Dimensions {
				btn, name, sel := &u.evs.all, "All cameras", u.evs.filter == ""
				if i > 0 {
					d := cams[i-1]
					btn, name, sel = u.pickBtn(d.DeviceID), d.Name(), u.evs.filter == d.DeviceID
				}
				return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					pointer.CursorPointer.Add(gtx.Ops)
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					c := colText
					if sel {
						c = colAccent
					}
					return layout.Inset{Left: 14, Right: 14, Top: 9, Bottom: 9}.Layout(gtx, u.label(unit.Sp(14), c, name).Layout)
				})
			})
		})
	})
}

// eventRowView: picture, camera, kind · time, clip length.
func (u *UI) eventRowView(gtx layout.Context, e tapo.Event) layout.Dimensions {
	btn := u.rowButton(e.ID)
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			pointer.CursorPointer.Add(gtx.Ops)
			bg := colSurface
			if btn.Hovered() {
				bg = colSurfaceHover
			}
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return panel(gtx, bg, 10, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.snapBox(gtx, e, 144, 81) }),
						layout.Rigid(layout.Spacer{Width: 14}.Layout),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									l := u.label(unit.Sp(15), colText, e.Camera)
									l.Font.Weight = font.Medium
									return l.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: 2}.Layout),
								layout.Rigid(u.label(unit.Sp(13), colTextDim, tapo.KindLabel(e.Kinds)+" · "+e.Time.Format("15:04")).Layout),
								layout.Rigid(layout.Spacer{Height: 2}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if e.Clip == nil {
										return u.label(unit.Sp(12), colTextDim, "No video").Layout(gtx)
									}
									return u.label(unit.Sp(12), colAccent, "▶ "+fmtDur(e.Clip.Duration)).Layout(gtx)
								}),
							)
						}),
					)
				})
			})
		})
	})
}

// snapBox draws an event's picture (or a placeholder) in w×h dp.
func (u *UI) snapBox(gtx layout.Context, e tapo.Event, w, h unit.Dp) layout.Dimensions {
	size := image.Pt(gtx.Dp(w), gtx.Dp(h))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Push(gtx.Ops).Pop()
	img := u.eventSnap(e)
	if img == nil {
		paint.FillShape(gtx.Ops, rgb(0x14171B), clip.Rect{Max: size}.Op())
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(22), gtx.Dp(22)))
			return icCamera.Layout(gtx, rgb(0x3A4049))
		})
		return layout.Dimensions{Size: size}
	}
	paint.FillShape(gtx.Ops, colBlack, clip.Rect{Max: size}.Op())
	widget.Image{Src: u.thumbCache("event:" + e.ID).get(img), Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	return layout.Dimensions{Size: size}
}
