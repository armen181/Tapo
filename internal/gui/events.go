package gui

import (
	"context"
	"fmt"
	"image"
	"math"
	"sort"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/tapo"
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
	kindSeg                 Segmented // All / Person / Motion
	rows                    map[string]*widget.Clickable
	list                    widget.List
	hlY                     spring             // the selection highlight (list content coordinates)
	hlSel                   string             // the event it is on (or sliding to)
	hlRect                  image.Rectangle    // where it was drawn, in the list's coordinates, last frame (tests)
	show                    string             // an event to scroll to when the list is next laid out
	anchor                  string             // the first event on screen last frame ("" at the top)…
	anchorRow               int                // …and its row: rows added above it don't move it
	pinned                  bool               // the pinned date's pointer area
	frameRows               []eventRow         // this frame\'s rows (day headers and events)
	seenBefore              time.Time          // the previous visit (rows newer than it get a dot)
	seenSel                 map[string]bool    // rows selected this visit (their dot goes)
	dotsDrawn               int                // dots drawn last frame (tests)
	arriving                map[string]*spring // rows added at the top, growing in
	showAll                 widget.Clickable   // an empty filtered list's way out
	toolbarH                int                // the toolbar's height last frame (tests)
	showAllShown            bool               // Show all was drawn last frame
	sticky                  string             // the date header pinned at the top, last frame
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
		if u.lastScreen != ScreenEvent { // a visit (not back from the list's own clip)
			v.seenBefore, v.seenSel = u.d.Settings.EventsSeenAt, map[string]bool{}
			u.d.Settings.EventsSeenAt = u.d.Now()
			u.saveSettings()
		}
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
	leave := func() {
		u.leaveEvent()
		if u.fullscreen { // a fullscreen clip ends with its screen
			u.setFullscreen(false)
		}
	}
	u.onLeave[ScreenEvent] = leave
	u.onLeave[ScreenEvents] = leave // the split view's clip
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
	v.toTop()
	for id, st := range v.snaps { // pictures that failed get another try
		if st.failed {
			delete(v.snaps, id)
		}
	}
	u.loadEvents()
}

// toTop starts the list at its top: other rows than before are coming.
func (v *eventsView) toTop() {
	v.list.Position = layout.Position{}
	v.show, v.anchor = "", ""
}

// keepPlace keeps the rows on screen where they are when others came in
// above them (at the top, the new ones show instead).
func (v *eventsView) keepPlace() {
	if v.anchor == "" || v.list.Position.First == 0 {
		return
	}
	if i := eventRowIndex(v.frameRows, v.anchor); i >= 0 {
		v.list.Position.First = max(v.list.Position.First+i-v.anchorRow, 0)
		v.anchorRow = i
	}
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
			grow := len(v.items) > 0 // rows arriving at a list on screen grow in
			for _, e := range got {
				if !v.ids[e.ID] {
					v.ids[e.ID] = true
					v.items = append(v.items, e)
					added = true
					if grow {
						if v.arriving == nil {
							v.arriving = map[string]*spring{}
						}
						s := &spring{}
						s.snap(0)
						s.set(1)
						v.arriving[e.ID] = s
					}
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

// forgetEvents drops the account's events, their pictures and what was
// loading (signed out).
func (u *UI) forgetEvents() {
	v := &u.evs
	v.gen++
	v.items, v.shown, v.frameRows, v.ids, v.arriving = nil, nil, nil, map[string]bool{}, nil
	v.before, v.more, v.loading, v.err, v.stale = time.Time{}, false, false, nil, true
	v.filter, v.kind, v.sel = "", kindAll, ""
	v.toTop()
	for id := range v.snaps {
		delete(u.thumbs, "event:"+id)
	}
	v.snaps = map[string]*snapState{}
	u.ev.e = tapo.Event{}
	r := &u.recent
	r.gen++
	r.items, r.at = nil, time.Time{}
	c := &u.cam.ev
	c.gen++
	c.id, c.items, c.err, c.loading = "", nil, nil, false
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

func (u *UI) rowButton(id string) *widget.Clickable { return lazy(&u.evs.rows, id) }

// Event kinds for the filter chips.
const (
	kindAll = iota
	kindPerson
	kindMotion
)

var kindLabels = [...]string{"All", "Person", "Motion"}

// ofKind reports whether the kind filter shows an event.
func ofKind(e tapo.Event, kind int) bool {
	return kind == kindAll || (tapo.KindLabel(e.Kinds) == "Person") == (kind == kindPerson)
}

// matches reports whether the list's filters show an event.
func (v *eventsView) matches(e tapo.Event) bool {
	return (v.filter == "" || v.filter == e.DeviceID) && ofKind(e, v.kind)
}

// filterKind keeps the events of a kind (Person: a person was detected;
// Motion: the others).
func filterKind(items []tapo.Event, kind int) []tapo.Event {
	if kind == kindAll {
		return items
	}
	var out []tapo.Event
	for _, e := range items {
		if ofKind(e, kind) {
			out = append(out, e)
		}
	}
	return out
}

// setEventKind filters the list by kind (the loaded events; Load more
// continues).
func (u *UI) setEventKind(k int) {
	if u.evs.kind != k {
		u.evs.kind = k
		u.evs.toTop()
	}
	u.redraw()
}

// eventRowIndex is the list row of an event (rows include day headers).
func eventRowIndex(rows []eventRow, id string) int {
	for i, r := range rows {
		if r.event != nil && r.event.ID == id {
			return i
		}
	}
	return -1 // not in the list (it was row 0: the selection drew over the first day's header)
}

// ensureVisible scrolls a list, view tall last frame, just enough for all
// of row i to be on screen.
func ensureVisible(l *widget.List, i, view int) {
	if i < 0 {
		return
	}
	p := &l.Position
	last := p.First + p.Count - 1
	switch {
	case p.Count == 0 || view <= 0 || i < p.First || i == p.First && p.Offset > 0:
		l.ScrollTo(i)
	case i > last || i == last && i > p.First && p.OffsetLast < 0:
		// The list fills backwards from the next row, just below its end: row i
		// ends there, whatever the heights.
		p.First, p.Offset, p.BeforeEnd = i+1, -view, true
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
	if v.loadMore.Clicked(gtx) {
		u.loadMoreEvents()
	}
	if v.retry.Clicked(gtx) {
		u.reloadEvents()
	}
	if v.showAll.Clicked(gtx) {
		u.setEventKind(0)
		u.setEventFilter("")
	}
	split := eventsSplit(u.winW)
	if !split && u.ev.clip != nil {
		u.leaveEvent() // the player pane is gone: stop its clip, keep the selection
	}
	v.shown = filterKind(v.items, v.kind)
	v.frameRows = eventRows(v.shown, u.d.Now()) // once per frame: the list and the detail use it
	v.keepPlace()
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
	u.ev.paneOrigin = u.contentOrigin.Add(image.Pt(listW+gtx.Dp(1), 0))
	lg := gtx
	lg.Constraints = layout.Exact(image.Pt(listW, size.Y))
	list(lg)
	paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Min: image.Pt(listW, 0), Max: image.Pt(listW+gtx.Dp(1), size.Y)}.Op())
	off := op.Offset(image.Pt(listW+gtx.Dp(1), 0)).Push(gtx.Ops)
	dg := gtx
	dg.Constraints = layout.Exact(image.Pt(size.X-listW-gtx.Dp(1), size.Y))
	// Hidden by a filter; an event only older than the loaded list plays on.
	hidden := v.sel != "" && u.ev.e.ID == v.sel && !v.matches(u.ev.e)
	if hidden && u.ev.clip != nil { // a filter hid the selection: stop its clip
		u.leaveEvent()
	}
	if v.sel == "" || u.ev.e.ID != v.sel || hidden {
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
		if !gtx.Focused(b) { // only the focused row gets arrow keys
			continue
		}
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
			// The list, laid out after this in the same frame, scrolls to it,
			// so the row exists when the focus moves at the frame's end.
			v.show = v.shown[j].ID
			u.focusTo(gtx, u.rowButton(v.shown[j].ID))
			if split {
				u.selectEvent(v.shown[j])
			}
		}
	}
}

func (u *UI) eventList(gtx layout.Context, pad unit.Dp, split bool) layout.Dimensions {
	v := &u.evs
	v.dotsDrawn, v.showAllShown = 0, false
	from := ""
	if v.filter != "" {
		if d, ok := u.device(v.filter); ok {
			from = " from " + d.Name()
		}
	}
	switch {
	case len(v.items) == 0 && v.loading:
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 32, colTextSecondary) })
	case len(v.items) == 0 && v.err != nil:
		return u.emptyState(gtx, icWarning, "Couldn't load events", friendly(v.err), &v.retry, "Try again")
	case len(v.items) == 0 && v.filter != "":
		v.showAllShown = true // a filter emptied the list: a way out
		return u.emptyState(gtx, icBell, "No events"+from, "Nothing in the last 7 days.", &v.showAll, "Show all")
	case len(v.items) == 0:
		return u.emptyState(gtx, icBell, "No events in the last 7 days", "Motion and person events from your cameras appear here.", nil, "")
	case len(v.shown) == 0 && !v.more:
		v.showAllShown = true
		return u.emptyState(gtx, icBell, "No "+strings.ToLower(kindLabels[v.kind])+" events"+from, "", &v.showAll, "Show all")
	}
	rows := v.frameRows
	n := len(rows)
	if v.more {
		n++
	}
	// Every header and row has a fixed height, so where each one is (for
	// the sliding selection and the pinned date) is known without asking.
	hh := gtx.Sp(tsCallout.Line) + gtx.Dp(gap4) + gtx.Dp(gap1)
	rh := max(gtx.Dp(54), gtx.Sp(tsCallout.Line+tsBody.Line+tsCaption.Line)) + gtx.Dp(16) + gtx.Dp(4)
	// Rows that just arrived grow from nothing (their height and opacity).
	grown := map[string]float32{}
	for id, s := range v.arriving {
		p := clamp01(s.value(gtx, springSmooth, u.reduceMotion()))
		if !s.moving() {
			delete(v.arriving, id)
			continue
		}
		grown[id] = p
	}
	itemH := func(i int) int {
		if i < len(rows) && rows[i].header != "" {
			return hh
		}
		if i < len(rows) {
			if p, ok := grown[rows[i].event.ID]; ok {
				return int(float32(rh)*p + 0.5)
			}
		}
		return rh
	}
	ys := make([]int, len(rows)+1) // where each row starts (prefix sums of the heights)
	for k := range rows {
		ys[k+1] = ys[k] + itemH(k)
	}
	itemY := func(i int) int { return ys[min(max(i, 0), len(rows))] }
	pd := gtx.Dp(pad)
	w := gtx.Constraints.Max.X
	pos := &v.list.Position
	// A row to show (a step, or an event opened from elsewhere): scroll just
	// enough for all of it, clear of the pinned date.
	if v.show != "" {
		if i := eventRowIndex(rows, v.show); i >= 0 {
			to := max(itemY(pos.First)+pos.Offset, itemY(i)+rh-gtx.Constraints.Max.Y)
			to = max(min(to, itemY(i)-hh), 0)
			first := 0
			for first+1 < len(rows) && ys[first+1] <= to {
				first++
			}
			pos.First, pos.Offset, pos.BeforeEnd = first, to-ys[first], true
			v.show = ""
		} else if !v.loading { // it isn't in the list
			v.show = ""
		}
	}
	// The wheel over the pinned date, which covers the rows under it.
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &v.pinned, Kinds: pointer.Press | pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Scroll {
			pos.Offset += int(math.Round(float64(e.Scroll.Y)))
			pos.BeforeEnd = true
		}
	}
	rec := op.Record(gtx.Ops)
	dims := u.scrollList(gtx, &v.list, n, func(gtx layout.Context, i int) layout.Dimensions {
		if i == len(rows) {
			return layout.Inset{Left: pad, Right: pad, Top: gap3, Bottom: gap6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &v.loadMore, "Load more", BtnOpts{Variant: Secondary, Busy: v.loading})
				})
			})
		}
		gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, itemH(i)))
		if r := rows[i]; r.header != "" {
			return u.dateHeader(gtx, pd, r.header)
		}
		e := *rows[i].event
		if p, ok := grown[e.ID]; ok { // growing in: clipped to its height, fading in
			h := itemH(i)
			defer clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, h)}.Push(gtx.Ops).Pop()
			defer paint.PushOpacity(gtx.Ops, p).Pop()
			layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.eventRowView(gtx, e, split && e.ID == v.sel, rh-gtx.Dp(4))
			})
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
		}
		layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.eventRowView(gtx, e, split && e.ID == v.sel, rh-gtx.Dp(4))
		})
		// The whole slot, gap included: the list stacks what is returned, and
		// itemY (the highlight, the pinned date) counts on it.
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, rh)}
	})
	list := rec.Stop()
	scroll := itemY(pos.First) + pos.Offset
	v.anchor = ""
	if f := pos.First; f > 0 {
		if f < len(rows) && rows[f].event == nil {
			f++ // a day's header: its first event
		}
		if f < len(rows) && rows[f].event != nil {
			v.anchor, v.anchorRow = rows[f].event.ID, f
		}
	}
	// The selection: an accent highlight sliding between rows.
	v.hlRect = image.Rectangle{}
	if sel := eventRowIndex(rows, v.sel); split && sel >= 0 {
		if y := float32(itemY(sel)); v.hlSel == v.sel {
			v.hlY.shift(y - v.hlY.target()) // its row moved (others came in above): it moves along
		} else {
			v.hlY.set(y)
		}
		v.hlSel = v.sel
		hy := int(v.hlY.value(gtx, springSmooth, u.reduceMotion())+0.5) - scroll
		st := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		fill := colAccent
		if u.unfocused {
			fill = curPalette.SelInactive
		}
		v.hlRect = image.Rect(pd, hy, w-pd, hy+rh-gtx.Dp(4))
		paint.FillShape(gtx.Ops, fill, clip.UniformRRect(v.hlRect, gtx.Dp(10)).Op(gtx.Ops))
		st.Pop()
	} else {
		v.hlY, v.hlSel = spring{}, "" // it appears in place next time
	}
	list.Add(gtx.Ops)
	// The date of the rows at the top stays pinned there, pushed up by the
	// next date.
	v.sticky = ""
	h := -1
	for i, r := range rows {
		if r.header != "" && itemY(i) < scroll {
			h = i
		}
	}
	if h >= 0 {
		top := 0
		for k := h + 1; k < len(rows); k++ {
			if rows[k].header != "" {
				top = min(0, itemY(k)-scroll-hh)
				break
			}
		}
		v.sticky = rows[h].header
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w-gtx.Dp(12), hh))
		st := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
		off := op.Offset(image.Pt(0, top)).Push(gtx.Ops)
		// Solid, and it takes the pointer: the rows under it neither show
		// through its text nor get its clicks.
		area := clip.Rect{Max: g.Constraints.Max}.Push(gtx.Ops)
		paint.Fill(gtx.Ops, colBg)
		event.Op(gtx.Ops, &v.pinned)
		area.Pop()
		u.dateHeader(g, pd, rows[h].header)
		off.Pop()
		st.Pop()
	}
	return dims
}

// dateHeader is a day's title in the list.
func (u *UI) dateHeader(gtx layout.Context, pad int, title string) layout.Dimensions {
	size := gtx.Constraints.Max
	m := op.Record(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: size}
	d := u.text(tsCallout, colTextSecondary, title).Layout(g)
	c := m.Stop()
	off := op.Offset(image.Pt(pad+gtx.Dp(gap1), size.Y-d.Size.Y-gtx.Dp(gap1))).Push(gtx.Ops)
	c.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: size}
}

func (u *UI) eventsHeader(gtx layout.Context, pad unit.Dp) layout.Dimensions {
	v := &u.evs
	sub := ""
	if n := len(v.shown); n > 0 {
		sub = itoa(n) + " events"
		if n == 1 {
			sub = "1 event"
		}
		if v.more {
			sub = itoa(n) + "+ events"
		}
	}
	kinds := func(gtx layout.Context) layout.Dimensions {
		d, p := u.segmented(gtx, &v.kindSeg, kindLabels[:], []*Icon{nil, icPerson, icMotion}, v.kind)
		if p >= 0 {
			u.setEventKind(p)
		}
		return d
	}
	camera := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(200))
		d := u.button(gtx, &v.camBtn, u.filterLabel(), BtnOpts{Variant: Secondary, Small: true, Icon: icCamera, Trail: icDropDown})
		u.menuAnchor(gtx, &v.camBtn, d.Size)
		return d
	}
	wide := widthDp(gtx) >= 800 // room for the kinds in the toolbar
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := u.toolbar(gtx, Toolbar{Title: "Events", Subtitle: sub, Trailing: func(gtx layout.Context) layout.Dimensions {
				if !wide {
					return camera(gtx)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(kinds),
					layout.Rigid(layout.Spacer{Width: gap2}.Layout),
					layout.Rigid(camera),
				)
			}})
			v.toolbarH = d.Size.Y
			return d
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if wide {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: pad, Right: pad, Bottom: gap2}.Layout(gtx, kinds)
		}),
	)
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
func (u *UI) eventRowView(gtx layout.Context, e tapo.Event, selected bool, h int) layout.Dimensions {
	btn := u.rowButton(e.ID)
	k := eventKind(e)
	a := u.anim(btn)
	w := gtx.Constraints.Max.X
	dims := btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(btn.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		semantic.SelectedOp(selected).Add(gtx.Ops)
		semanticButton(gtx, k.Label+" at "+e.Camera+", "+eventWhen(e.Time, u.d.Now()))
		size := image.Pt(w, h)
		if !selected && hv > 0 {
			paint.FillShape(gtx.Ops, colorAlpha(colControlHover, uint8(200*hv)), clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(10)).Op(gtx.Ops))
		}
		tc, sc, kc := colText, colTextSecondary, k.Color
		if selected && !u.unfocused {
			tc, sc, kc = colOnAccent, onAccentDim(), colOnAccent
		}
		g := gtx
		g.Constraints = layout.Exact(size)
		layout.UniformInset(gap2).Layout(g, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.snapBox(gtx, e, 96, 54) }),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										d := gtx.Dp(6)
										box := image.Pt(d+gtx.Dp(5), gtx.Dp(15))
										if u.evs.seenBefore.IsZero() {
											return layout.Dimensions{} // no dots this visit: no gutter
										}
										if !u.evs.unseenEvent(e) {
											return layout.Dimensions{Size: box} // the same gutter: rows stay aligned
										}
										u.evs.dotsDrawn++
										c := colAccent // a Mail-style dot: new since the last visit
										if selected && !u.unfocused {
											c = colOnAccent
										}
										paint.FillShape(gtx.Ops, c, clip.Ellipse{Min: image.Pt(0, (box.Y-d)/2), Max: image.Pt(d, (box.Y+d)/2)}.Op(gtx.Ops))
										return layout.Dimensions{Size: box}
									}),
									layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.icon(gtx, k.Icon, 15, kc, true) }),
									layout.Rigid(layout.Spacer{Width: 5}.Layout),
									layout.Flexed(1, u.text(tsCallout, tc, k.Label).Layout),
									layout.Rigid(u.text(tsCaption, sc, e.Time.Format("15:04")).Layout),
								)
							}),
							layout.Rigid(u.text(tsBody, tc, e.Camera).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								dur := "No video"
								if e.Clip != nil {
									dur = fmtDur(e.Clip.Duration)
								}
								return u.text(tsCaption, sc, dur).Layout(gtx)
							}),
						)
					})
				}),
			)
		})
		u.focusRing(gtx, btn, size, rButton)
		return layout.Dimensions{Size: size}
	})
	// Right-click: Play, Open live view.
	u.contextMenu(gtx, btn, dims.Size, func() []MenuItem {
		return []MenuItem{{Label: "Play", Icon: icPlay}, {Label: "Open live view", Icon: icCamera}}
	}, func(i int) {
		switch i {
		case 0:
			if eventsSplit(u.winW) {
				u.selectEvent(e)
			} else {
				u.OpenEvent(e)
			}
		case 1:
			u.OpenCamera(e.DeviceID)
		}
	})
	return dims
}

// snapBox draws an event's picture (or a placeholder) in w×h dp.
func (u *UI) snapBox(gtx layout.Context, e tapo.Event, w, h unit.Dp) layout.Dimensions {
	size := image.Pt(gtx.Dp(w), gtx.Dp(h))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Push(gtx.Ops).Pop()
	img := u.eventSnap(e)
	if img == nil {
		if s := u.evs.snaps[e.ID]; s != nil && s.loading {
			u.shimmer(gtx, size, 8)
			return layout.Dimensions{Size: size}
		}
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

// unseen reports a row newer than the previous visit that hasn't been
// selected since.
func (v *eventsView) unseen(id string) bool {
	for _, e := range v.items {
		if e.ID == id {
			return v.unseenEvent(e)
		}
	}
	return false
}

func (v *eventsView) unseenEvent(e tapo.Event) bool {
	return !v.seenBefore.IsZero() && e.Time.After(v.seenBefore) && !v.seenSel[e.ID]
}

// markSeen clears an event's dot (it was selected or opened).
func (v *eventsView) markSeen(id string) {
	if v.seenSel == nil {
		v.seenSel = map[string]bool{}
	}
	v.seenSel[id] = true
}

// showAllBtn is the empty filtered list's Show all, when it is shown.
func (v *eventsView) showAllBtn() (*widget.Clickable, bool) { return &v.showAll, v.showAllShown }
