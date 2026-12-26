package gui

import (
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func TestEvents_SegmentedFilter(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	x.click(centre(t, &x, "Person"))
	x.frame(u, 1280, 800)
	if u.evs.kind != kindPerson {
		t.Fatalf("kind %d after clicking Person", u.evs.kind)
	}
	seg := &u.evs.kindSeg.btns[kindPerson]
	for i := 0; i < 40 && u.ringTag != seg; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != seg {
		t.Fatal("Tab never reached the kind filter")
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.evs.kind != kindMotion {
		t.Fatalf("Right: kind %d, want Motion", u.evs.kind)
	}
}

func TestEvents_StickyHeader(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	frame(u, 1280, 800)
	rows := eventRows(u.evs.shown, u.d.Now())
	h := -1 // a date (not the first) with enough rows after it to scroll there
	for i, r := range rows {
		if i > 0 && r.header != "" && len(rows)-i >= 14 {
			h = i
			break
		}
	}
	if h < 0 {
		t.Fatalf("no second date with rows after it in %d rows", len(rows))
	}
	u.evs.list.Position.First, u.evs.list.Position.Offset = h+2, 0 // into that date
	frame(u, 1280, 800)
	if u.evs.sticky != rows[h].header {
		t.Fatalf("sticky header %q, want %q", u.evs.sticky, rows[h].header)
	}
	u.evs.list.Position.First = 0
	frame(u, 1280, 800)
	if u.evs.sticky != "" {
		t.Fatalf("at the top: sticky header %q, want none (the first header is in place)", u.evs.sticky)
	}
}

func TestEvents_TimeTopRight(t *testing.T) {
	u, _, _ := clipEvents(t, 4)
	u.recordTexts = true
	frame(u, 1280, 800)
	e := u.evs.shown[0]
	if !slices.Contains(u.lastTexts, e.Time.Format("15:04")) {
		t.Fatalf("no time %q on its own in %q", e.Time.Format("15:04"), u.lastTexts)
	}
}

func TestEvents_SelectionSlides(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[0])
	for i := 0; i < 30; i++ {
		x.advance(25 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	y0 := u.evs.hlY.x
	u.selectEvent(u.evs.shown[3])
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	ym := u.evs.hlY.x
	for i := 0; i < 30; i++ {
		x.advance(25 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	y3 := u.evs.hlY.x
	if !(ym > y0 && ym < y3) {
		t.Fatalf("highlight y: %v, then %v at 60 ms, then %v — want it sliding", y0, ym, y3)
	}
}

func TestEvents_RowContextMenu(t *testing.T) {
	u, _, clips := clipEvents(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	e := u.evs.shown[2]
	p := centre(t, &x, eventKind(e).Label+" at "+e.Camera+", "+eventWhen(e.Time, u.d.Now()))
	x.send(pointer.Move, p, 0)
	x.send(pointer.Press, p, pointer.ButtonSecondary)
	x.send(pointer.Release, p, 0)
	x.frame(u, 1280, 800)
	var labels []string
	for _, it := range u.menu.items {
		labels = append(labels, it.Label)
	}
	if !slices.Equal(labels, []string{"Play", "Open live view"}) {
		t.Fatalf("row menu %q", labels)
	}
	u.chooseMenu(0)
	x.frame(u, 1280, 800)
	if u.evs.sel != e.ID || len(*clips) == 0 {
		t.Fatalf("Play: sel %q, clips %d", u.evs.sel, len(*clips))
	}
}

func TestEventDetail_TransportInsideVideo(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[0])
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	seek, ok := boundsOf(&x, "Seek bar")
	if !ok {
		t.Fatal("no seek bar")
	}
	if !seek.In(u.ev.videoWin) {
		t.Fatalf("seek bar %v outside the video %v", seek, u.ev.videoWin)
	}
}

func TestEventDetail_Metadata(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	u.recordTexts = true
	frame(u, 1280, 900)
	e := u.evs.shown[0]
	u.selectEvent(e)
	frame(u, 1280, 900)
	for _, s := range []string{"Camera", e.Camera, "Time", "Kind"} {
		if !slices.Contains(u.lastTexts, s) {
			t.Fatalf("no %q in the event's details (texts %q)", s, u.lastTexts)
		}
	}
}
