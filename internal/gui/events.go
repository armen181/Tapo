package gui

import (
	"context"
	"fmt"
	"image"
	"sort"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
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
	shown    []tapo.Event // items of the chosen kind, last frame
	ids      map[string]bool
	before   time.Time
	more     bool
	loading  bool
	stale    bool // reload on entering (new events, or an event opened from elsewhere)
	err      error
	gen      int
	filter   string // device id, "" for all cameras
	kind     int    // kindAll, kindPerson or kindMotion
	sel      string // the event shown beside the list (split view)
	snaps    map[string]*snapState
	inflight int

	camBtn, loadMore, retry widget.Clickable
	kindBtns                [3]widget.Clickable
	rows                    map[string]*widget.Clickable
	list                    widget.List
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
	u.onLeave[ScreenEvents] = u.leaveEvent // the split view's clip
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
	st.used = u.frameNo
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
		oldest, id := u.frameNo+1, ""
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

// Event kinds for the filter chips.
const (
	kindAll = iota
	kindPerson
	kindMotion
)

var kindLabels = [...]string{"All", "Person", "Motion"}

// filterKind keeps the events of a kind (Person: a person was detected;
// Motion: the others).
func filterKind(items []tapo.Event, kind int) []tapo.Event {
	if kind == kindAll {
		return items
	}
	var out []tapo.Event
	for _, e := range items {
		if (tapo.KindLabel(e.Kinds) == "Person") == (kind == kindPerson) {
			out = append(out, e)
		}
	}
	return out
}

// setEventKind filters the list by kind (the loaded events; Load more
// continues).
func (u *UI) setEventKind(k int) {
	u.evs.kind = k
	u.redraw()
}

// eventRowIndex is the list row of an event (rows include day headers).
func eventRowIndex(rows []eventRow, id string) int {
	for i, r := range rows {
		if r.event != nil && r.event.ID == id {
			return i
		}
	}
	return 0
}

// ensureVisible scrolls a list just enough for row i to be on screen.
func ensureVisible(l *widget.List, i int) {
	p := l.Position
	switch {
	case i < p.First || p.Count == 0:
		l.ScrollTo(i)
	case i >= p.First+p.Count-1:
		l.ScrollTo(max(0, i-p.Count+2))
	}
}

// eventsSplit: windows at least 1000 dp wide show the list and the player
// side by side.
func eventsSplit(w unit.Dp) bool { return w >= 1000 }

// openEventCameraMenu opens the camera filter menu.
func (u *UI) openEventCameraMenu() {
	cams := u.d.Account.Cameras()
	items := []MenuItem{{Label: "All cameras", Icon: icGrid, Selected: u.evs.filter == ""}}
	for _, d := range cams {
		items = append(items, MenuItem{Label: d.Name(), Icon: icCamera, Selected: u.evs.filter == d.DeviceID})
	}
	u.openMenu(&u.evs.camBtn, items, func(i int) {
		if i == 0 {
			u.setEventFilter("")
		} else if i-1 < len(cams) {
			u.setEventFilter(cams[i-1].DeviceID)
		}
	}, TipBelow)
}

// layoutEvents is the Events screen: the header with filters, then the
// list, and beside it the selected event on wide windows.
func (u *UI) layoutEvents(gtx layout.Context) layout.Dimensions {
	v := &u.evs
	if v.camBtn.Clicked(gtx) {
		u.openEventCameraMenu()
	}
	for k := range v.kindBtns {
		if v.kindBtns[k].Clicked(gtx) {
			u.setEventKind(k)
		}
	}
	if v.loadMore.Clicked(gtx) {
		u.loadMoreEvents()
	}
	if v.retry.Clicked(gtx) {
		u.reloadEvents()
	}
	split := eventsSplit(u.winW)
	if !split && u.ev.clip != nil {
		u.leaveEvent() // the player pane is gone: stop its clip, keep the selection
	}
	v.shown = filterKind(v.items, v.kind)
	for i := range v.shown {
		e := v.shown[i]
		if u.rowButton(e.ID).Clicked(gtx) {
			if split {
				if e.ID == v.sel && u.ev.clip != nil {
					u.toggleClip() // the playing event: pause or play it
				} else {
					u.selectEvent(e)
				}
			} else {
				u.OpenEvent(e)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			}
		}
	}
	u.eventKeys(gtx, split)
	pad := screenPad(widthDp(gtx))
	size := gtx.Constraints.Max
	list := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.eventsHeader(gtx, pad) }),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.eventList(gtx, pad, split) }),
		)
	}
	if !split {
		return list(gtx)
	}
	listW := min(gtx.Dp(420), size.X/2)
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(listW, size.Y))
	list(lg)
	paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Min: image.Pt(listW, 0), Max: image.Pt(listW+gtx.Dp(1), size.Y)}.Op())
	off := op.Offset(image.Pt(listW+gtx.Dp(1), 0)).Push(gtx.Ops)
	dg := gtx
	dg.Constraints = layout.Exact(image.Pt(size.X-listW-gtx.Dp(1), size.Y))
	if v.sel == "" || u.ev.e.ID != v.sel {
		u.emptyState(dg, icPlay, "Select an event", "Pick an event on the left to play its clip.", nil, "")
	} else {
		u.layoutEventDetail(dg, false)
	}
	off.Pop()
	return layout.Dimensions{Size: size}
}

// eventKeys: Up/Down on a focused row move to the next or previous event
// (in the split view the selection, and its clip, follow).
func (u *UI) eventKeys(gtx layout.Context, split bool) {
	v := &u.evs
	for i, e := range v.shown {
		b := u.rowButton(e.ID)
		for {
			ev, ok := gtx.Event(key.Filter{Focus: b, Name: key.NameUpArrow}, key.Filter{Focus: b, Name: key.NameDownArrow})
			if !ok {
				break
			}
			ke, ok := ev.(key.Event)
			if !ok || ke.State != key.Press {
				continue
			}
			j := i + 1
			if ke.Name == key.NameUpArrow {
				j = i - 1
			}
			if j < 0 || j >= len(v.shown) {
				continue
			}
			u.kbd = true
			// Scroll first: the list is laid out after this in the same
			// frame, so the row exists when the focus moves at its end.
			ensureVisible(&v.list, eventRowIndex(eventRows(v.shown, u.d.Now()), v.shown[j].ID))
			u.focusTo(gtx, u.rowButton(v.shown[j].ID))
			if split {
				u.selectEvent(v.shown[j])
			}
		}
	}
}

func (u *UI) eventList(gtx layout.Context, pad unit.Dp, split bool) layout.Dimensions {
	v := &u.evs
	switch {
	case len(v.items) == 0 && v.loading:
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 32, colTextSecondary) })
	case len(v.items) == 0 && v.err != nil:
		return u.emptyState(gtx, icWarning, "Couldn't load events", friendly(v.err), &v.retry, "Try again")
	case len(v.items) == 0:
		return u.emptyState(gtx, icBell, "No events in the last 7 days", "Motion and person events from your cameras appear here.", nil, "")
	case len(v.shown) == 0 && !v.more:
		return u.emptyState(gtx, icBell, "No "+strings.ToLower(kindLabels[v.kind])+" events", "", nil, "")
	}
	rows := eventRows(v.shown, u.d.Now())
	n := len(rows)
	if v.more {
		n++
	}
	v.list.Axis = layout.Vertical
	return material.List(u.th, &v.list).Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
		return layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if i == len(rows) {
				return layout.Inset{Top: gap3, Bottom: gap6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &v.loadMore, "Load more", BtnOpts{Variant: Secondary, Busy: v.loading})
					})
				})
			}
			if r := rows[i]; r.header != "" {
				return layout.Inset{Top: gap4, Bottom: gap2}.Layout(gtx, u.text(tsCallout, colTextSecondary, r.header).Layout)
			}
			e := *rows[i].event
			return u.eventRowView(gtx, e, split && e.ID == v.sel)
		})
	})
}

func (u *UI) eventsHeader(gtx layout.Context, pad unit.Dp) layout.Dimensions {
	v := &u.evs
	title := tsTitle
	if widthClass(u.winW) >= WExpanded && !eventsSplit(u.winW) || widthClass(widthDp(gtx)) >= WExpanded {
		title = tsLargeTitle
	}
	return layout.Inset{Top: pad, Left: pad, Right: pad, Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, u.text(title, colText, "Events").Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						d := u.button(gtx, &v.camBtn, u.filterLabel(), BtnOpts{Variant: Secondary, Small: true, Icon: icCamera, Trail: icDropDown})
						u.menuAnchor(gtx, &v.camBtn, d.Size)
						return d
					}),
				)
			}),
			layout.Rigid(layout.Spacer{Height: gap3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &v.kindBtns[0], kindLabels[0], v.kind == kindAll)
					}),
					layout.Rigid(layout.Spacer{Width: gap2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &v.kindBtns[1], kindLabels[1], v.kind == kindPerson)
					}),
					layout.Rigid(layout.Spacer{Width: gap2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.chip(gtx, &v.kindBtns[2], kindLabels[2], v.kind == kindMotion)
					}),
				)
			}),
		)
	})
}

func (u *UI) filterLabel() string {
	for _, d := range u.d.Account.Cameras() {
		if d.DeviceID == u.evs.filter {
			return d.Name()
		}
	}
	return "All cameras"
}

// eventRowView: the picture, the kind (icon, colour bar, label), the
// camera, the time and the clip's length.
func (u *UI) eventRowView(gtx layout.Context, e tapo.Event, selected bool) layout.Dimensions {
	btn := u.rowButton(e.ID)
	pw, ph := unit.Dp(160), unit.Dp(90)
	if widthClass(u.winW) == WCompact {
		pw, ph = 120, 68
	}
	k := eventKind(e)
	return layout.Inset{Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.listRow(gtx, btn, selected, func(gtx layout.Context) layout.Dimensions {
			semanticButton(gtx, k.Label+" at "+e.Camera+", "+eventWhen(e.Time, u.d.Now()))
			m := op.Record(gtx.Ops)
			d := layout.UniformInset(gap2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.snapBox(gtx, e, pw, ph) }),
					layout.Rigid(layout.Spacer{Width: gap3}.Layout),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(16), gtx.Dp(16)))
											return k.Icon.Layout(gtx, k.Color)
										}),
										layout.Rigid(layout.Spacer{Width: gap1}.Layout),
										layout.Rigid(u.text(tsCallout, colText, k.Label).Layout),
									)
								}),
								layout.Rigid(layout.Spacer{Height: 2}.Layout),
								layout.Rigid(u.text(tsBody, colText, e.Camera).Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									dur := "No video"
									if e.Clip != nil {
										dur = fmtDur(e.Clip.Duration)
									}
									return u.text(tsCaption, colTextSecondary, e.Time.Format("15:04")+" · "+dur).Layout(gtx)
								}),
							)
						})
					}),
				)
			})
			m.Stop().Add(gtx.Ops)
			return d
		})
	})
}

// snapBox draws an event's picture (or a placeholder) in w×h dp.
func (u *UI) snapBox(gtx layout.Context, e tapo.Event, w, h unit.Dp) layout.Dimensions {
	size := image.Pt(gtx.Dp(w), gtx.Dp(h))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(rControl)).Push(gtx.Ops).Pop()
	img := u.eventSnap(e)
	if img == nil {
		paint.FillShape(gtx.Ops, colControl, clip.Rect{Max: size}.Op())
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(22), gtx.Dp(22)))
			return icCamera.Layout(gtx, colTextTertiary)
		})
		return layout.Dimensions{Size: size}
	}
	paint.FillShape(gtx.Ops, colBlack, clip.Rect{Max: size}.Op())
	widget.Image{Src: u.thumbCache("event:" + e.ID).get(img), Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	return layout.Dimensions{Size: size}
}
