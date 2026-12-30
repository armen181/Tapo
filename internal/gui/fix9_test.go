package gui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/armen181/Tapo/internal/tapo"
)

// GUI review after v0.1.0: one test per fixed finding.

// eventRowBounds is where an event's row is in the window.
func eventRowBounds(t *testing.T, u *UI, x *routed, e tapo.Event) image.Rectangle {
	t.Helper()
	label := eventKind(e).Label + " at " + e.Camera + ", " + eventWhen(e.Time, u.d.Now())
	b, ok := boundsOf(x, label)
	if !ok {
		t.Fatalf("the row of %s (%q) isn't on screen", e.ID, label)
	}
	return b
}

// listTop is where the events list starts in a window h tall (it ends at
// the window's bottom).
func listTop(u *UI, h int) int { return h - u.scrollOf(&u.evs.list).view }

// checkHighlight fails unless the selection's highlight is on its row.
func checkHighlight(t *testing.T, u *UI, x *routed, h int, what string) {
	t.Helper()
	row := eventRowBounds(t, u, x, u.ev.e)
	hl := u.evs.hlRect
	if y := hl.Min.Y + listTop(u, h); abs32(float32(y-row.Min.Y)) > 1 || abs32(float32(hl.Dy()-row.Dy())) > 1 {
		t.Fatalf("%s: the highlight of %s is at y %d, %d tall; its row is at %d, %d tall", what, u.evs.sel, y, hl.Dy(), row.Min.Y, row.Dy())
	}
}

func newEvent(id string, at time.Time) tapo.Event {
	return tapo.Event{ID: id, DeviceID: "Padest-id", Camera: "Padest", Kinds: []string{"PD"}, Time: at}
}

func arrive(u *UI, fe *fakeEvents, e tapo.Event) {
	fe.mu.Lock()
	fe.events = append([]tapo.Event{e}, fe.events...)
	fe.mu.Unlock()
	u.addNewestEvents()
	u.Drain()
}

func TestFix9_EventHighlightOnItsRow(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		u, _, _ := clipEvents(t, 60)
		u.d.Settings.TextScale = scale
		var x routed
		x.frame(u, 1280, 800)
		for _, i := range []int{0, 1, 3, 4} { // over the first day's rows
			u.selectEvent(u.evs.shown[i])
			x.frame(u, 1280, 800)
			x.frame(u, 1280, 800)
			checkHighlight(t, u, &x, 800, "at the top")
		}
		for _, i := range []int{8, 17, 29} { // past day headers, scrolled part of a row
			u.evs.list.Position.First, u.evs.list.Position.Offset = eventRowIndex(u.evs.frameRows, u.evs.shown[i].ID)-2, 13
			u.selectEvent(u.evs.shown[i])
			x.frame(u, 1280, 800)
			x.frame(u, 1280, 800)
			checkHighlight(t, u, &x, 800, "scrolled")
		}
	}
}

func TestFix9_EventHighlightStaysOnItsRowWhenEventsArrive(t *testing.T) {
	u, fe, _ := clipEvents(t, 20)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[1])
	steps(u, x, 1280, 800, time.Second)
	arrive(u, fe, newEvent("new", evNow.Add(time.Second)))
	for i := 0; i < 40; i++ { // the new row grows in above the selection
		steps(u, x, 1280, 800, 16*time.Millisecond)
		checkHighlight(t, u, x, 800, "a row growing in above")
	}
}

func TestFix9_ScrolledListStaysPutWhenEventsArrive(t *testing.T) {
	u, fe, _ := clipEvents(t, 60)
	var x routed
	x.frame(u, 1280, 800)
	u.evs.list.Position.First, u.evs.list.Position.Offset = 10, 5
	x.frame(u, 1280, 800)
	e := u.evs.shown[12]
	before := eventRowBounds(t, u, &x, e)
	arrive(u, fe, newEvent("new", evNow.Add(time.Second)))
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if after := eventRowBounds(t, u, &x, e); after != before {
		t.Fatalf("an event arriving moved the rows being read from %v to %v", before, after)
	}
	// At the top the new event shows.
	u.evs.list.Position.First, u.evs.list.Position.Offset = 0, 0
	x.frame(u, 1280, 800)
	n := newEvent("new2", evNow.Add(2*time.Second))
	arrive(u, fe, n)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.evs.list.Position.First != 0 {
		t.Fatalf("at the top, an event arriving scrolled the list to row %d", u.evs.list.Position.First)
	}
	eventRowBounds(t, u, &x, n)
}

// inView fails unless the selected event's row is whole, below the pinned date.
func inView(t *testing.T, u *UI, x *routed, what string) {
	t.Helper()
	row := eventRowBounds(t, u, x, u.ev.e)
	top := listTop(u, 800)
	if u.evs.sticky != "" {
		top += 18 + 16 + 4 // the pinned date
	}
	if row.Min.Y < top || row.Max.Y > 800 {
		t.Fatalf("%s: the selected row is at %v, outside the visible %d–800", what, row, top)
	}
}

func TestFix9_SteppingKeepsTheRowInView(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[0])
	for i := 0; i < 28; i++ {
		u.stepEvent(1)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
		inView(t, u, &x, "stepping down")
	}
	u.evs.list.Position.Offset += 30 // a row partly cut off at the top
	x.frame(u, 1280, 800)
	for i := 0; i < 28; i++ {
		u.stepEvent(-1)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
		inView(t, u, &x, "stepping up")
	}
}

func TestFix9_OpenEventAFilterHides(t *testing.T) {
	for name, filter := range map[string]func(u *UI){
		"kind":   func(u *UI) { u.setEventKind(kindMotion) },
		"camera": func(u *UI) { u.setEventFilter("mejtex-id") },
	} {
		u, _, clips := clipEvents(t, 10)
		u.recordTexts = true
		filter(u)
		u.Drain()
		frame(u, 1280, 800)
		u.ShowCameras()
		u.Drain()
		e := someEvents(10)[0] // a person at Padest: neither filter shows it
		u.OpenEvent(e)         // from Live or a notification
		u.Drain()
		frame(u, 1280, 800)
		frame(u, 1280, 800)
		if len(*clips) != 1 || (*clips)[0].closes != 0 || hasText(u, "Select an event") {
			t.Errorf("%s filter: opening an event it hides doesn't play it (texts %q)", name, u.lastTexts)
		}
		if eventRowIndex(u.evs.frameRows, e.ID) < 0 {
			t.Errorf("%s filter: the opened event isn't in the list", name)
		}
	}
}

func TestFix9_OpenEventOlderThanTheList(t *testing.T) {
	u, _, clips := clipEvents(t, 60)
	u.recordTexts = true
	u.ShowCameras()
	u.Drain()
	frame(u, 1280, 800)
	u.OpenEvent(someEvents(60)[44]) // the list loads 30
	u.Drain()
	frame(u, 1280, 800)
	frame(u, 1280, 800)
	if len(*clips) != 1 || (*clips)[0].closes != 0 || hasText(u, "Select an event") {
		t.Fatalf("an event older than the loaded list doesn't play (texts %q)", u.lastTexts)
	}
}

func TestFix9_OpenedEventIsScrolledTo(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	var x routed
	x.frame(u, 1280, 800)
	u.ShowCameras()
	u.Drain()
	x.frame(u, 1280, 800)
	u.OpenEvent(someEvents(60)[24])
	x.frame(u, 1280, 800) // still loading
	u.Drain()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	inView(t, u, &x, "opened from Live")
	checkHighlight(t, u, &x, 800, "opened from Live")
}

func TestFix9_ANewListStartsAtTheTop(t *testing.T) {
	for name, change := range map[string]func(u *UI){
		"a new visit":     func(u *UI) { u.ShowCameras(); u.ShowEvents() },
		"another kind":    func(u *UI) { u.setEventKind(kindMotion) },
		"another camera":  func(u *UI) { u.setEventFilter("Padest-id") },
		"the same camera": nil,
	} {
		u, _, _ := clipEvents(t, 60)
		var x routed
		x.frame(u, 1280, 800)
		u.evs.list.Position.First, u.evs.list.Position.Offset = 8, 20
		x.frame(u, 1280, 800)
		want := 0
		if change != nil {
			change(u)
		} else { // choosing what is chosen already changes nothing
			u.setEventFilter("")
			u.setEventKind(kindAll)
			want = 8
		}
		u.Drain()
		x.frame(u, 1280, 800)
		if got := u.evs.list.Position.First; got != want {
			t.Errorf("%s: the list is at row %d, want %d", name, got, want)
		}
	}
}

func TestFix9_BackKeepsTheListsPlace(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	var x routed
	x.frame(u, 800, 700)
	u.evs.list.Position.First, u.evs.list.Position.Offset = 8, 20
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[9])
	u.Drain()
	x.frame(u, 800, 700)
	u.Back()
	u.Drain()
	x.frame(u, 800, 700)
	if p := u.evs.list.Position; p.First != 8 || p.Offset != 20 {
		t.Fatalf("back from a clip the list is at %d/%d, want 8/20", p.First, p.Offset)
	}
}

func TestFix9_PinnedDateCoversItsRows(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	x := &routed{}
	x.frame(u, 1280, 800)
	u.evs.list.Position.First, u.evs.list.Position.Offset = 4, 10
	x.frame(u, 1280, 800)
	if u.evs.sticky == "" {
		t.Fatal("no pinned date")
	}
	p := f32.Pt(float32(u.contentOrigin.X+200), float32(listTop(u, 800)+18))
	x.click(p)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.evs.sel != "" {
		t.Fatalf("a click on the pinned date chose the event under it (%s)", u.evs.sel)
	}
	// The wheel over it scrolls the list all the same.
	at := func() int { return u.evs.list.Position.First*1000 + u.evs.list.Position.Offset }
	before := at()
	x.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: p, Scroll: f32.Pt(0, 40)})
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if at() <= before {
		t.Fatal("the wheel over the pinned date doesn't scroll the list")
	}
}

func TestFix9_StepFromAHiddenSelection(t *testing.T) {
	u, _, _ := clipEvents(t, 12)
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[4]) // a person event
	x.frame(u, 1280, 800)
	u.setEventKind(kindMotion)
	x.frame(u, 1280, 800)
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	if u.evs.sel != "e5" {
		t.Fatalf("↓ from a hidden selection chose %q, want e5, the next older event shown", u.evs.sel)
	}
	u.selectEvent(someEvents(12)[4])
	x.frame(u, 1280, 800)
	x.key(key.NameUpArrow, 0)
	x.frame(u, 1280, 800)
	if u.evs.sel != "e3" {
		t.Fatalf("↑ from a hidden selection chose %q, want e3, the next newer event shown", u.evs.sel)
	}
}

func TestFix9_NarrowThenWideKeepsTheEvent(t *testing.T) {
	u, _, _ := clipEvents(t, 12)
	u.recordTexts = true
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[1])
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[4]) // on its own screen
	x.frame(u, 800, 700)
	u.Back()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.evs.sel != "e4" || hasText(u, "Select an event") {
		t.Fatalf("wide again: %q selected, texts %q; want the event last shown", u.evs.sel, u.lastTexts)
	}
}

func TestFix9_SidebarHighlightScrollsWithItsCamera(t *testing.T) {
	u, a, _ := signedInUI(t, 10)
	u.d.Settings.ReduceMotion = false
	u.d.Settings.SidebarInCamera = true
	x := &routed{}
	x.advance(0)
	d := a.cams[4]
	u.OpenCamera(d.DeviceID)
	x.frame(u, 1280, 480)
	steps(u, x, 1280, 480, time.Second)
	check := func(what string) {
		t.Helper()
		row := sidebarBounds(t, x, u, d.Name())
		if hl := u.side.hlRect.Add(u.sidebarAt); abs32(float32(hl.Min.Y-row.Min.Y)) > 1 {
			t.Fatalf("%s: the highlight is at y %d, its camera's row at %d", what, hl.Min.Y, row.Min.Y)
		}
	}
	check("at rest")
	for i := 0; i < 5; i++ {
		u.side.list.Position.Offset += 12
		steps(u, x, 1280, 480, 16*time.Millisecond)
		check("scrolling")
	}
}

// focusedItem is the open menu's item with the keyboard focus (-1: none).
func focusedItem(u *UI, x *routed) int {
	for i := range u.menu.btns {
		if x.r.Source().Focused(&u.menu.btns[i]) {
			return i
		}
	}
	return -1
}

func TestFix9_MenuKeysSkipSeparators(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	u.openAccountMenu()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	var pickable []int
	for i, it := range u.menu.items {
		if !it.Disabled && !it.Separator {
			pickable = append(pickable, i)
		}
	}
	press := func(k key.Name, want int) {
		t.Helper()
		x.key(k, 0)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
		if got := focusedItem(u, &x); got != want {
			t.Fatalf("%s: item %d has the focus, want %d", k, got, want)
		}
	}
	last := pickable[len(pickable)-1]
	for _, i := range pickable[1:] {
		press(key.NameDownArrow, i)
	}
	press(key.NameDownArrow, last)
	press(key.NameHome, pickable[0])
	press(key.NameEnd, last)
	press(key.NameUpArrow, pickable[len(pickable)-2])
}

func TestFix9_LongMenuShowsTheFocusedItem(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	a := u.d.Account.(*fakeAccount)
	for i := 0; i < 15; i++ {
		a.cams = append(a.cams, tapo.Device{DeviceID: "x" + itoa(i), Alias: "x" + itoa(i), DeviceType: "SMART.IPCAMERA"})
	}
	var x routed
	u.setEventFilter("x12")
	u.Drain()
	x.frame(u, 1280, 800)
	u.openEventCameraMenu()
	want := firstPickable(u.menu.items)
	for i := 0; i < 3; i++ {
		x.frame(u, 1280, 800)
	}
	shown := func(i int) bool {
		p := u.menu.list.Position
		return i >= p.First && i < p.First+p.Count && !(i == p.First && p.Offset > 0) && !(i == p.First+p.Count-1 && p.OffsetLast < 0)
	}
	if got := focusedItem(u, &x); got != want || !shown(want) {
		t.Fatalf("the chosen camera is item %d; item %d has the focus, the menu shows %+v", want, got, u.menu.list.Position)
	}
	for _, k := range []key.Name{key.NameHome, key.NameEnd, key.NameHome} {
		x.key(k, 0)
		want = 0
		if k == key.NameEnd {
			want = len(u.menu.items) - 1
		}
		for i := 0; i < 3; i++ {
			x.frame(u, 1280, 800)
		}
		if got := focusedItem(u, &x); got != want || !shown(want) {
			t.Fatalf("%s: item %d has the focus, want %d; the menu shows %+v", k, got, want, u.menu.list.Position)
		}
	}
}

func TestFix9_PrefsTabStartsAtTheTop(t *testing.T) {
	u, _, _ := signedInUI(t, 10)
	var x routed
	x.frame(u, 1280, 500)
	u.openPrefs(prefsNotifications)
	x.frame(u, 1280, 500)
	x.frame(u, 1280, 500)
	u.prefs.list.Position.First, u.prefs.list.Position.Offset = 1, 200
	x.frame(u, 1280, 500)
	u.prefs.tabs[prefsAppearance].Click()
	x.frame(u, 1280, 500)
	x.frame(u, 1280, 500)
	if p := u.prefs.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatalf("the next tab opens scrolled to %d/%d", p.First, p.Offset)
	}
}

func TestFix9_PrefsTabsFit(t *testing.T) {
	for _, scale := range []float64{1, 1.5} {
		for _, w := range []int{360, 500, 760, 1280} {
			u, _, _ := signedInUI(t, 4)
			u.d.Settings.TextScale = scale
			var x routed
			u.openPrefs(prefsGeneral)
			x.frame(u, w, 700)
			x.frame(u, w, 700)
			last, _ := boundsOf(&x, prefsTabNames[prefsTabs-1])
			cl, ok := boundsOf(&x, "Close (Esc)")
			if !ok || last.Empty() {
				t.Fatalf("%d dp at %.0f %%: no tabs or close button", w, 100*scale)
			}
			if last.Max.X > cl.Min.X {
				t.Errorf("%d dp at %.0f %%: the last tab (%v) runs under the close button (%v)", w, 100*scale, last, cl)
			}
			if need := 22 + 3 + int(16*scale); last.Dy()-14 < need { // 8 dp above, 6 below
				t.Errorf("%d dp at %.0f %%: tabs %d tall cut their %d dp of icon and label", w, 100*scale, last.Dy(), need)
			}
		}
	}
}

func TestFix9_PrefsCapsuleFollowsAResize(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.openPrefs(prefsAbout)
	x.frame(u, 1000, 700)
	steps(u, x, 1000, 700, time.Second)
	x.advance(16 * time.Millisecond)
	x.frame(u, 640, 700)
	x.advance(16 * time.Millisecond)
	x.frame(u, 640, 700)
	if u.prefs.hlX.moving() {
		t.Fatal("resizing the window slides the selected tab's capsule: it must stay on its tab")
	}
}

func TestFix9_SignOutForgetsEvents(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	fe := &fakeEvents{events: someEvents(6)}
	u.d.Events = func() Events { return fe }
	u.d.Now = func() time.Time { return evNow }
	u.reloadRecent()
	u.OpenCamera(a.cams[0].DeviceID)
	u.setPanelTab(tabEvents)
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[0])
	if len(u.recent.items) == 0 || len(u.evs.items) == 0 || len(u.cam.ev.items) == 0 {
		t.Fatal("no events to forget")
	}
	u.SignOut()
	u.Drain()
	if len(u.recent.items) != 0 || len(u.evs.items) != 0 || len(u.cam.ev.items) != 0 || u.evs.sel != "" || len(u.evs.snaps) != 0 {
		t.Fatalf("after signing out: %d recent, %d listed, %d of the camera, %q selected, %d pictures — another account would see them",
			len(u.recent.items), len(u.evs.items), len(u.cam.ev.items), u.evs.sel, len(u.evs.snaps))
	}
	fe.mu.Lock()
	fe.events = nil
	fe.mu.Unlock()
	u.SignIn("other@example.com", "pw", false) // at once: within the strip's reload pause
	u.Drain()
	if !u.recent.at.Equal(evNow) || len(u.recent.items) != 0 {
		t.Fatalf("the next account's Live: loaded at %v, %d events", u.recent.at, len(u.recent.items))
	}
}

func TestFix9_InspectorEventsStayCurrent(t *testing.T) {
	u, a, fe := eventsUI(t, 6)
	id := a.cams[0].DeviceID
	u.d.Settings.SetAlert(id, true)
	u.OpenCamera(id)
	frame(u, 1920, 1000)
	if !u.cam.panelOpen {
		u.togglePanel()
	}
	u.setPanelTab(tabEvents)
	u.Drain()
	n := len(u.cam.ev.items)
	add := func(eid string) tapo.Event {
		e := tapo.Event{ID: eid, DeviceID: id, Camera: "Padest", Kinds: []string{"PD"}, Time: evNow}
		fe.mu.Lock()
		fe.events = append([]tapo.Event{e}, fe.events...)
		fe.mu.Unlock()
		return e
	}
	u.handleNewEvents([]tapo.Event{add("new1")})
	if len(u.cam.ev.items) != n {
		t.Fatal("the list blinks empty while it reloads")
	}
	u.Drain()
	frame(u, 1920, 1000)
	u.Drain()
	if got := len(u.cam.ev.items); got != n+1 {
		t.Errorf("a new event of this camera: the inspector lists %d events, want %d", got, n+1)
	}
	add("new2") // with alerts off nothing says so: opening the camera again looks
	u.ShowCameras()
	u.Drain()
	u.OpenCamera(id)
	frame(u, 1920, 1000)
	u.Drain()
	if got := len(u.cam.ev.items); got != n+2 {
		t.Errorf("opening the camera again: the inspector lists %d events, want %d", got, n+2)
	}
}

func TestFix9_SidebarOverAFullscreenCamera(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.d.Settings.SidebarInCamera = true // docked before: the video still fills the screen
	var x routed
	u.OpenCamera(a.cams[0].DeviceID)
	x.frame(u, 1280, 800)
	u.setFullscreen(true)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if r := u.cam.videoRect; r != image.Rect(0, 0, 1280, 800) || len(u.navRects) != 0 {
		t.Fatalf("fullscreen: the video is at %v, %d sidebar rows shown", r, len(u.navRects))
	}
	u.toggleSidebar()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if len(u.navRects) == 0 {
		t.Fatal("fullscreen: the Cameras button shows no sidebar")
	}
	u.escape()
	x.frame(u, 1280, 800)
	if u.side.overlayOpen || !u.fullscreen {
		t.Fatalf("Esc: sidebar open %v, fullscreen %v; want only the sidebar closed", u.side.overlayOpen, u.fullscreen)
	}
}

func TestFix9_TileKeysShowTheWholeTile(t *testing.T) {
	u, a, _ := signedInUI(t, 10)
	var x routed
	x.frame(u, 1280, 600)
	cols := 0
	for ; cols < len(a.cams); cols++ { // tiles in the first row
		if b := liveTile(t, &x, u, a.cams[cols].Name()); cols > 0 && b.Min.Y != liveTile(t, &x, u, a.cams[0].Name()).Min.Y {
			break
		}
	}
	check := func(what string, i int) {
		t.Helper()
		x.frame(u, 1280, 600)
		x.frame(u, 1280, 600)
		b := liveTile(t, &x, u, a.cams[i].Name())
		if top := 600 - u.scrollOf(&u.camList).view; b.Min.Y < top || b.Max.Y > 600 {
			t.Fatalf("%s: the focused tile is at %v, outside the visible %d–600", what, b, top)
		}
	}
	x.r.Source().Execute(key.FocusCmd{Tag: u.cardButton(a.cams[0].DeviceID)})
	x.frame(u, 1280, 600)
	i := 0
	for ; i+cols < len(a.cams); i += cols {
		x.key(key.NameDownArrow, 0)
		check("↓", i+cols)
	}
	for ; i > 0; i -= cols {
		u.camList.Position.Offset += 25
		x.frame(u, 1280, 600)
		x.key(key.NameUpArrow, 0)
		check("↑", i-cols)
	}
}

// allBounds is every labelled control's place in the window.
func allBounds(x *routed, label string) []image.Rectangle {
	var out []image.Rectangle
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Label == label {
				out = append(out, n.Desc.Bounds)
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	return out
}

// liveTile finds a camera's tile (its name is in the sidebar too).
func liveTile(t *testing.T, x *routed, u *UI, name string) image.Rectangle {
	t.Helper()
	for _, b := range allBounds(x, name) {
		if b.Min.X >= u.contentOrigin.X {
			return b
		}
	}
	t.Fatalf("no tile %q on screen", name)
	return image.Rectangle{}
}

// inkRows is the first and last row of r with a pixel unlike its corner.
func inkRows(img *image.RGBA, r image.Rectangle) (top, bottom int) {
	bg := img.RGBAAt(r.Min.X, r.Min.Y)
	top, bottom = -1, -1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if !nearColour(img.RGBAAt(x, y), color.NRGBA{R: bg.R, G: bg.G, B: bg.B, A: 255}, 40) {
				if top < 0 {
					top = y
				}
				bottom = y
				break
			}
		}
	}
	return top, bottom
}

func TestFix9_AccentRingWhole(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 4)
	p := newPix(t, 1280, 800)
	var x routed
	u.openPrefs(prefsAppearance)
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	b, ok := boundsOf(&x, "System accent")
	if !ok {
		t.Fatal("no accent swatches")
	}
	n, y := 0, (b.Min.Y+b.Max.Y)/2
	for i := b.Min.X; i < b.Min.X+4; i++ {
		if nearColour(img.RGBAAt(i, y), colText, 60) {
			n++
		}
	}
	if n < 2 {
		t.Fatalf("the chosen accent's 2 px ring is %d px wide at its side: cut off", n)
	}
}

func TestFix9_SidebarHeadingsWhole(t *testing.T) {
	restoreColours(t)
	for _, scale := range []float64{1, 1.5} {
		u, _, _ := signedInUI(t, 4)
		u.d.Settings.TextScale = scale
		p := newPix(t, 1280, 800)
		var x routed
		p.frame(t, u, &x)
		img := p.frame(t, u, &x)
		// "Library" sits just above the first row; its y goes below the line.
		row := u.navRects[0]
		line := int(14 * scale)
		top := row.Min.Y - 6 - line
		_, y := inkRows(img, image.Rect(row.Min.X+8, top, row.Min.X+70, row.Min.Y))
		_, l := inkRows(img, image.Rect(row.Min.X+8, top, row.Min.X+12, row.Min.Y)) // the L: on the line
		if need := int(2.4 * scale); y-l < need {
			t.Errorf("%.0f %%: Library's y goes %d px below the line, want at least %d: cut off", 100*scale, y-l, need)
		}
	}
}

func TestFix9_MenuShortcutsLineUp(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 4)
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	u.openAccountMenu()
	u.menu.focus = -1 // no highlighted row
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	b, ok := boundsOf(&x, "Preferences…")
	if !ok {
		t.Fatal("no Preferences… in the account menu")
	}
	label, _ := inkRows(img, image.Rect(b.Min.X+34, b.Min.Y+1, b.Min.X+42, b.Max.Y-1)) // its P
	short, _ := inkRows(img, image.Rect(b.Max.X-60, b.Min.Y+1, b.Max.X-4, b.Max.Y-1))
	if label < 0 || short < 0 || short < label-1 || short > label+3 {
		t.Fatalf("Preferences… starts at y %d, its shortcut at %d: not on one line", label-b.Min.Y, short-b.Min.Y)
	}
}

func TestFix9_SwitcherStartsAtTheTop(t *testing.T) {
	u, x := switcherOn(t, 10, 1280, 260) // short: its results scroll
	for i := 0; i < 7; i++ {
		x.key(key.NameDownArrow, 0)
		x.frame(u, 1280, 260)
	}
	if u.switcher.list.Position.First == 0 {
		t.Fatal("the results didn't scroll with the selection")
	}
	typeText(u, x, 1280, 260, "a") // the best match is the first
	x.frame(u, 1280, 260)
	if p := u.switcher.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatalf("typing: the best match is scrolled away (%d/%d)", p.First, p.Offset)
	}
	u.switcher.list.Position.First = 2
	u.closeSwitcher()
	u.openSwitcher()
	x.frame(u, 1280, 260)
	if p := u.switcher.list.Position; p.First != 0 || p.Offset != 0 {
		t.Fatalf("opened again: the first result is scrolled away (%d/%d)", p.First, p.Offset)
	}
}

func TestFix9_FarSpringEndsSmoothly(t *testing.T) {
	var s spring
	s.snap(3000)
	s.set(4000) // a selection far down a long list
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	prev, step := s.x, float32(0)
	for i := 0; i < 300 && s.moving(); i++ {
		now = now.Add(16 * time.Millisecond)
		x := s.value(layout.Context{Ops: new(op.Ops), Now: now}, springSmooth, false)
		step, prev = x-prev, x
	}
	if s.moving() || step > 1 {
		t.Fatalf("the slide ends with a jump of %.1f px", step)
	}
}
