package gui

import (
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

func TestEvents_UnseenDots(t *testing.T) {
	u, _, _ := eventsUI(t, 6)
	u.d.Settings.EventsSeenAt = evNow.Add(-2 * time.Hour) // e0 (now) and e1 (−97 min) are newer
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	frame(u, 1280, 800)
	if !u.evs.unseen("e0") || !u.evs.unseen("e1") || u.evs.unseen("e2") {
		t.Fatalf("unseen e0 %v e1 %v e2 %v: rows newer than the last visit get a dot", u.evs.unseen("e0"), u.evs.unseen("e1"), u.evs.unseen("e2"))
	}
	if u.evs.dotsDrawn < 2 {
		t.Fatalf("%d dots drawn, want 2", u.evs.dotsDrawn)
	}
	u.rowButton("e0").Click()
	frame(u, 1280, 800)
	if u.evs.unseen("e0") {
		t.Fatal("selecting an unseen row keeps its dot")
	}
}

func TestEvents_FirstRunNoDots(t *testing.T) {
	u, _, _ := eventsUI(t, 6)
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	if u.evs.unseen("e0") || u.evs.dotsDrawn != 0 {
		t.Fatal("dots on the first visit (nothing was seen before)")
	}
}

func TestEvents_SeenSavedOnEnter(t *testing.T) {
	u, _, _ := eventsUI(t, 6)
	u.ShowEvents()
	if got := u.d.Settings.EventsSeenAt; !got.Equal(evNow) {
		t.Fatalf("EventsSeenAt %v after a visit, want %v", got, evNow)
	}
	u.Drain() // saved in the background
	u2 := LoadSettings(u.d.Settings.path)
	if !u2.EventsSeenAt.Equal(evNow) {
		t.Fatalf("saved EventsSeenAt %v", u2.EventsSeenAt)
	}
}

func TestEvents_ArrivalsGrowIn(t *testing.T) {
	u, _, fe := eventsUI(t, 6)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.ShowEvents()
	u.Drain()
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	fe.mu.Lock()
	fe.events = append([]tapo.Event{{ID: "new", DeviceID: "Padest-id", Camera: "Padest", Kinds: []string{"PD"}, Time: evNow.Add(time.Minute)}}, fe.events...)
	fe.mu.Unlock()
	u.addNewestEvents()
	u.Drain()
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 60*time.Millisecond)
	p, ok := u.evs.arriving["new"]
	if !ok {
		t.Fatal("the new row isn't growing in")
	}
	if v := p.x; v <= 0 || v >= 1 {
		t.Fatalf("new row at %v of its height 60 ms in, want growing", v)
	}
	steps(u, x, 1280, 800, time.Second)
	if _, still := u.evs.arriving["new"]; still {
		t.Fatal("the new row never finished growing")
	}
}

func TestEvents_FilteredEmptyShowAll(t *testing.T) {
	u, _, _ := eventsUI(t, 3) // e1 is mejtex's only event: motion
	u.recordTexts = true
	u.ShowEvents()
	u.Drain()
	u.setEventFilter("mejtex-id") // mejtex has only motion events in the fixture
	u.Drain()
	u.setEventKind(1) // Person
	frame(u, 1280, 800)
	if !hasText(u, "No person events from mejtex") {
		t.Fatalf("texts %q", u.lastTexts)
	}
	b, ok := u.evs.showAllBtn()
	if !ok {
		t.Fatal("no Show all")
	}
	b.Click()
	frame(u, 1280, 800)
	u.Drain()
	if u.evs.kind != 0 || u.evs.filter != "" {
		t.Fatalf("Show all: kind %d filter %q", u.evs.kind, u.evs.filter)
	}
}

func TestEvents_KindInToolbarWhenWide(t *testing.T) {
	u, _, _ := eventsUI(t, 6)
	u.d.Settings.HideSidebar = true
	u.ShowEvents()
	u.Drain()
	var x routed
	x.frame(u, 900, 700) // not split: the list has the whole width
	all, ok := boundsOf(&x, "All")
	if !ok {
		t.Fatal("no kind control")
	}
	if all.Max.Y > u.evs.toolbarH {
		t.Fatalf("kind control %v below the toolbar (height %d) at 900", all, u.evs.toolbarH)
	}
	x.frame(u, 600, 700)
	all, _ = boundsOf(&x, "All")
	if all.Min.Y < u.evs.toolbarH {
		t.Fatalf("kind control %v in the toolbar at 600", all)
	}
}

func TestInspector_ShowAllInEvents(t *testing.T) {
	u, a, _ := eventsUI(t, 6)
	u.OpenCamera(a.cams[0].DeviceID)
	frame(u, 1920, 1000) // the inspector opens at this width
	u.setPanelTab(tabEvents)
	u.Drain()
	frame(u, 1920, 1000)
	u.Drain()
	frame(u, 1920, 1000)
	u.cam.ev.showAll.Click()
	frame(u, 1920, 1000)
	if u.Screen() != ScreenEvents || u.evs.filter != a.cams[0].DeviceID {
		t.Fatalf("screen %v filter %q: Show all in Events opens this camera's events", u.Screen(), u.evs.filter)
	}
}

func TestEvents_CountCopy(t *testing.T) {
	u, _, _ := eventsUI(t, 40)
	u.recordTexts = true
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	if !u.evs.more {
		t.Skip("the fixture's first page has no more")
	}
	n := len(u.evs.shown)
	if want := itoa(n) + "+ events"; !hasText(u, want) {
		t.Fatalf("texts %q, want %q", u.lastTexts, want)
	}
}

func TestEvents_NoHighlightWithoutSelection(t *testing.T) {
	u, _, _ := eventsUI(t, 6)
	u.ShowEvents()
	u.Drain()
	u.evs.sel = "" // nothing selected
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	img := p.frame(t, u, x)
	for y := 100; y < 800; y += 2 {
		if nearColour(img.RGBAAt(600, y), colAccent, 10) {
			t.Fatalf("an accent highlight at y %d with nothing selected", y)
		}
	}
	if got := eventRowIndex(eventRows(u.evs.shown, evNow), "nope"); got != -1 {
		t.Fatalf("eventRowIndex of a missing event = %d, want -1", got)
	}
}

func TestEvents_FilterHidingSelectionClearsDetail(t *testing.T) {
	u, _, clips := clipEvents(t, 6)
	u.recordTexts = true
	frame(u, 1280, 800)
	u.rowButton(u.evs.shown[0].ID).Click() // a person event at Padest
	frame(u, 1280, 800)
	if u.ev.clip == nil {
		t.Fatal("the selected event isn't playing")
	}
	u.setEventKind(2) // Motion: the selection is filtered out
	frame(u, 1280, 800)
	frame(u, 1280, 800)
	if !hasText(u, "Select an event") {
		t.Fatalf("texts %q: the detail still shows an event the list hides", u.lastTexts)
	}
	if c := (*clips)[0]; c.closes == 0 {
		t.Fatal("the hidden event's clip keeps playing")
	}
}
