package gui

import (
	"errors"
	"image"
	"os"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// Second GUI review after v0.1.0: one test per fixed finding.

// slowListen is a sound device that opens only when it gets a value from open.
type slowListen struct {
	fakeListen
	open chan struct{}
}

func (l *slowListen) Start(d tapo.Device, q relay.Quality) error {
	<-l.open
	return l.fakeListen.Start(d, q)
}

// waitFor waits for a background task, applying results like the window does.
func waitFor(t *testing.T, u *UI, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("timed out waiting for %s", what)
		}
		u.applyPending()
	}
}

// Listen on, off and on again while the sound device is still opening: the
// button must stay on with the sound, or leaving the camera wouldn't stop it.
func TestFix10_ListenAgainWhileStarting(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	l := &slowListen{open: make(chan struct{})}
	u.d.Listen = l
	u.OpenCamera(u.d.Account.Cameras()[0].DeviceID)
	u.toggleListen()
	u.toggleListen()
	u.toggleListen()
	l.open <- struct{}{} // the first start is through, then the stop; the second start waits
	waitFor(t, u, "the stop", func() bool { return len(l.log()) == 2 })
	time.Sleep(20 * time.Millisecond) // the results are posted
	u.applyPending()
	var x routed
	x.frame(u, 1280, 800)
	if !u.cam.listening {
		t.Error("the button went off while the sound was still starting")
	}
	l.open <- struct{}{}
	u.Drain()
	x.frame(u, 1280, 800)
	if !u.cam.listening || !l.Active() {
		t.Errorf("button on: %v, sound on: %v; want both", u.cam.listening, l.Active())
	}
	u.Back()
	u.Drain()
	if l.Active() {
		t.Error("the sound goes on after leaving the camera")
	}
}

// Stepping to an event while more are loading scrolls to it once; it must
// not hold the list there until they are in.
func TestFix10_StepDoesNotHoldTheList(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[0])
	x.frame(u, 1280, 800)
	u.evs.loading = true // the next page is on its way
	u.stepEvent(1)
	x.frame(u, 1280, 800)
	row := eventRowBounds(t, u, &x, u.evs.shown[4])
	at := layout.FPt(row.Min.Add(row.Size().Div(2)))
	for i := 0; i < 5; i++ {
		x.r.Queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, 200)})
		x.frame(u, 1280, 800)
	}
	x.frame(u, 1280, 800)
	if p := u.evs.list.Position; p.First < 8 {
		t.Fatalf("the wheel can't move the list while it loads: at row %d, offset %d", p.First, p.Offset)
	}
}

// A clip that failed gets a new address (with the current session) when
// it is played again, and goes on from where it stopped.
func TestFix10_FailedClipPlaysFromANewAddress(t *testing.T) {
	u, _, clips := clipEvents(t, 6)
	var x routed
	x.frame(u, 1280, 800)
	u.selectEvent(u.evs.shown[0])
	x.frame(u, 1280, 800)
	old := (*clips)[0]
	old.mu.Lock()
	old.state, old.pos, old.err = video.ClipFailed, 5*time.Second, errors.New("ffmpeg: 403 Forbidden")
	old.mu.Unlock()
	x.frame(u, 1280, 800)
	u.toggleClip()
	x.frame(u, 1280, 800)
	if len(*clips) != 2 {
		t.Fatalf("%d clips: the failed one, whose address may have expired, played again", len(*clips))
	}
	c := (*clips)[1]
	if u.ev.clip != Clip(c) || c.plays != 1 || c.pos != 5*time.Second || old.closes != 1 {
		t.Fatalf("new clip: plays %d at %v; old one closed %d times", c.plays, c.pos, old.closes)
	}
}

// lateRedraw reports a redraw asked for at a moment that has passed: the
// window then draws without a pause.
func lateRedraw(x *routed) (time.Duration, bool) {
	at, ok := x.r.WakeupTime()
	if ok && !at.IsZero() && at.Before(x.now) {
		return x.now.Sub(at), true
	}
	return 0, false
}

// Controls that stay on screen (the Keep controls visible setting, the
// pointer resting on them) don't make the window redraw all the time.
func TestFix10_KeptControlsDontRedrawForever(t *testing.T) {
	cases := map[string]func(t *testing.T) *UI{
		"camera": func(t *testing.T) *UI {
			u, a, feeds := signedInUI(t, 4)
			u.OpenCamera(a.cams[0].DeviceID)
			f := feeds.feed(a.cams[0].DeviceID)
			f.frame, f.status = testPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
			return u
		},
		"clip": func(t *testing.T) *UI {
			u, _, _ := clipEvents(t, 6)
			var x routed
			x.frame(u, 1280, 800)
			u.selectEvent(u.evs.shown[0])
			return u
		},
	}
	for name, open := range cases {
		u := open(t)
		u.d.Settings.KeepControls = true
		now := evNow
		u.d.Now = func() time.Time { return now }
		x := &routed{now: now}
		u.pointerMoved()
		u.ev.lastMove = now
		for i := 0; i < 20; i++ { // ten seconds without touching anything
			now = now.Add(500 * time.Millisecond)
			x.now = now
			x.frame(u, 1280, 800)
			u.Drain()
		}
		x.r.WakeupTime() // what queued events asked for
		x.now = now.Add(time.Second)
		now = x.now
		x.frame(u, 1280, 800)
		if by, late := lateRedraw(x); late {
			t.Errorf("%s: a redraw %v overdue: the window redraws at full speed while nothing changes", name, by)
		}
	}
}

// A snapshot that can't be written (a full disk) leaves no broken file.
func TestFix10_FailedSnapshotLeavesNoFile(t *testing.T) {
	dir := t.TempDir()
	if _, err := saveSnapshot(dir, "cam", image.NewRGBA(image.Rectangle{}), evNow); err == nil { // PNG has no empty pictures
		t.Fatal("saving an empty picture worked")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 0 {
		t.Fatalf("left behind: %v (%v)", files, err)
	}
}

// settled reports whether nothing asks for another frame: no animation is
// running and the pointer, at rest, enters and leaves nothing.
func settled(u *UI, x *routed, w, h int) bool {
	x.r.WakeupTime() // what earlier frames asked for
	x.advance(16 * time.Millisecond)
	x.frame(u, w, h)
	at, ok := x.r.WakeupTime()
	return !ok || at.After(x.now)
}

// The pointer resting on a list's scroll track: the thumb shows and stays
// (its drag area covered the hover area, so it came and went).
func TestFix10_ScrollThumbStaysUnderThePointer(t *testing.T) {
	u, _, _ := clipEvents(t, 60)
	x := &routed{}
	x.advance(0)
	x.frame(u, 1280, 800)
	row := eventRowBounds(t, u, x, u.evs.shown[3])
	x.send(pointer.Move, f32.Pt(float32(row.Max.X+16), 600), 0) // past the row's margin
	steps(u, x, 1280, 800, 200*time.Millisecond)
	s := u.scrollOf(&u.evs.list)
	for i := 0; i < 200; i++ { // longer than the thumb takes to go away
		rest := settled(u, x, 1280, 800)
		if !rest || !s.hovered || s.v != 1 {
			t.Fatalf("frame %d: hovered %v, thumb %v, settled %v; want a thumb that stays", i, s.hovered, s.v, rest)
		}
	}
	x.send(pointer.Move, f32.Pt(900, 600), 0)
	steps(u, x, 1280, 800, 3*time.Second)
	if s.hovered || s.v != 0 || !settled(u, x, 1280, 800) {
		t.Fatalf("after leaving: hovered %v, thumb %v", s.hovered, s.v)
	}
}

// The Recent strip's arrows scroll smoothly and then come to rest.
func TestFix10_RecentStripComesToRest(t *testing.T) {
	u, x := liveWithRecent(t)
	b := cardBounds(t, u, x, 1)
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+20), float32(b.Min.Y+20)), 0)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	x.click(centre(t, x, "Scroll right"))
	steps(u, x, 1280, 800, 4*time.Second)
	if s := &u.recent.scroll; s.moving() {
		t.Fatalf("the strip is still moving after 4 s, at %v on its way to %v", s.x, s.target())
	}
}

// The window gets wider while the strip scrolls: the place it was going to
// is past the new end, and it stops there.
func TestFix10_RecentStripRestsAfterResize(t *testing.T) {
	u, x := liveWithRecent(t)
	b := cardBounds(t, u, x, 1)
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+20), float32(b.Min.Y+20)), 0)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	for i := 0; i < 2; i++ {
		x.click(centre(t, x, "Scroll right"))
		steps(u, x, 1280, 800, 60*time.Millisecond)
	}
	steps(u, x, 2000, 800, 4*time.Second)
	if s := &u.recent.scroll; s.moving() {
		t.Fatalf("the strip is still moving after 4 s, at %v on its way to %v", s.x, s.target())
	}
}

// The pointer resting on one of the strip's arrows keeps the arrows shown
// (the arrow covered the area that shows them).
func TestFix10_RecentArrowStaysUnderThePointer(t *testing.T) {
	u, x := liveWithRecent(t)
	b := cardBounds(t, u, x, 1)
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+20), float32(b.Min.Y+20)), 0)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	x.send(pointer.Move, centre(t, x, "Scroll right"), 0)
	for i := 0; i < 60; i++ {
		steps(u, x, 1280, 800, 16*time.Millisecond)
		if v := u.recent.arrowsV; v < 0.99 {
			t.Fatalf("frame %d: arrows %v with the pointer on one, want shown", i, v)
		}
	}
}

// The pointer resting on the snapshot card's button keeps the card (the
// button covered the area that holds it).
func TestFix10_SnapshotCardStaysUnderThePointer(t *testing.T) {
	u, x := playingRouted(t)
	u.d.OpenFolder = func(string) error { return nil }
	snapshotNow(t, u, x)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	x.send(pointer.Move, centre(t, x, "Show in folder"), 0)
	steps(u, x, 1280, 800, snapCardFor+2*time.Second)
	if !u.snap.on {
		t.Fatal("the card went away under the pointer")
	}
	x.send(pointer.Move, f32.Pt(300, 300), 0)
	steps(u, x, 1280, 800, snapCardFor+2*time.Second)
	if u.snap.on {
		t.Fatal("the card stays after the pointer left")
	}
}
