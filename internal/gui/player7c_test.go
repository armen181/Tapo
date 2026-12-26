package gui

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/video"
)

// semanticOf finds a semantic node by its label.
func semanticOf(x *routed, label string) (input.SemanticNode, bool) {
	var hit input.SemanticNode
	found := false
	var walk func(ns []input.SemanticNode)
	walk = func(ns []input.SemanticNode) {
		for _, n := range ns {
			if n.Desc.Label == label && !found {
				hit, found = n, true
			}
			walk(n.Children)
		}
	}
	walk(x.r.AppendSemantics(nil))
	return hit, found
}

func clickLabel(t *testing.T, x *routed, label string) {
	t.Helper()
	b, ok := boundsOf(x, label)
	if !ok {
		t.Fatalf("no %q", label)
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
}

func TestPlayer_ChevronsStep(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var x routed
	x.frame(u, 800, 700)
	items := u.evs.shown
	u.OpenEvent(items[1]) // narrow: its own screen
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	clickLabel(t, &x, "Older event (↓)")
	x.frame(u, 800, 700)
	if u.ev.e.ID != items[2].ID {
		t.Fatalf("Older: event %q, want %q", u.ev.e.ID, items[2].ID)
	}
	clickLabel(t, &x, "Newer event (↑)")
	x.frame(u, 800, 700)
	clickLabel(t, &x, "Newer event (↑)")
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	if u.ev.e.ID != items[0].ID {
		t.Fatalf("Newer twice: event %q, want %q", u.ev.e.ID, items[0].ID)
	}
	if n, ok := semanticOf(&x, "Newer event (↑)"); !ok || !n.Desc.Disabled {
		t.Fatal("Newer isn't disabled on the newest event")
	}
}

func TestEvents_ArrowKeysWithoutFocus(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var x routed
	x.frame(u, 1280, 800)
	items := u.evs.shown
	u.rowButton(items[0].ID).Click()
	x.frame(u, 1280, 800)
	for _, k := range []struct {
		name key.Name
		want int
	}{{key.NameDownArrow, 1}, {"J", 2}, {"K", 1}, {key.NameUpArrow, 0}} {
		x.key(k.name, 0)
		x.frame(u, 1280, 800)
		if u.evs.sel != items[k.want].ID {
			t.Fatalf("%s: selected %q, want row %d (%q)", k.name, u.evs.sel, k.want, items[k.want].ID)
		}
	}
}

func TestEvents_KeysIgnoredWhileTyping(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var x routed
	x.frame(u, 1280, 800)
	items := u.evs.shown
	u.rowButton(items[0].ID).Click()
	x.frame(u, 1280, 800)
	u.openShortcuts() // a dialog: the screen waits
	x.frame(u, 1280, 800)
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	if u.evs.sel != items[0].ID {
		t.Fatalf("↓ under a dialog moved the selection to %q", u.evs.sel)
	}
}

func endedClip(t *testing.T, row int) (*UI, *routed, []*fakeClip) {
	t.Helper()
	u, _, clips := clipEvents(t, 6)
	x := &routed{}
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[row])
	x.frame(u, 800, 700)
	c := (*clips)[len(*clips)-1]
	c.mu.Lock()
	c.state, c.pos = video.ClipEnded, c.dur
	c.mu.Unlock()
	u.recordTexts = true
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	return u, x, *clips
}

func TestPlayer_ClipEndOverlay(t *testing.T) {
	u, x, clips := endedClip(t, 0)
	if !hasText(u, "Replay") || !hasText(u, "Next event") {
		t.Fatalf("texts %q: a finished clip offers Replay and Next event", u.lastTexts)
	}
	c := clips[len(clips)-1]
	clickLabel(t, x, "Replay")
	x.frame(u, 800, 700)
	if c.Position() != 0 || c.State() != video.ClipPlaying {
		t.Fatalf("Replay: position %v state %v", c.Position(), c.State())
	}
	// The last event with a clip has no next one.
	last := len(u.evs.shown) - 1
	for last > 0 && u.evs.shown[last].Clip == nil {
		last--
	}
	u2, _, _ := endedClip(t, last)
	if hasText(u2, "Next event") && u2.olderEvent() == nil {
		t.Fatal("Next event offered on the oldest event")
	}
}

func TestPlayer_FKeyFullscreen(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var full []bool
	u.d.Fullscreen = func(on bool) { full = append(full, on) }
	var x routed
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[0])
	x.frame(u, 800, 700)
	x.key("F", 0)
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	if len(full) != 1 || !full[0] || !u.fullscreen {
		t.Fatalf("F: fullscreen calls %v", full)
	}
	if len(u.navRects) != 0 {
		t.Fatal("the sidebar is drawn over the fullscreen clip")
	}
	if u.ev.videoWin.Dx() != 800 {
		t.Fatalf("fullscreen clip %v wide, want the window", u.ev.videoWin)
	}
	x.key(key.NameEscape, 0)
	x.frame(u, 800, 700)
	if len(full) != 2 || full[1] || u.Screen() != ScreenEvent {
		t.Fatalf("Esc: fullscreen calls %v, screen %v (Esc leaves fullscreen first)", full, u.Screen())
	}
}

func TestPlayer_TransportAutoHides(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[0])
	x.frame(u, 800, 700)
	steps(u, x, 800, 700, 2900*time.Millisecond)
	if u.ev.tV < 0.99 {
		t.Fatalf("transport %v at 2.9 s, want shown", u.ev.tV)
	}
	steps(u, x, 800, 700, 600*time.Millisecond)
	if u.ev.tV != 0 {
		t.Fatalf("transport %v at 3.5 s without a move, want hidden", u.ev.tV)
	}
	c := u.ev.videoWin.Min.Add(u.ev.videoWin.Size().Div(2))
	x.send(pointer.Move, f32.Pt(float32(c.X), float32(c.Y)), 0)
	x.frame(u, 800, 700)
	steps(u, x, 800, 700, 300*time.Millisecond)
	if u.ev.tV < 0.99 {
		t.Fatalf("transport %v after a move, want shown", u.ev.tV)
	}
}

func TestPlayer_SeekBubble(t *testing.T) {
	u, _, clips := clipEvents(t, 6)
	u.recordTexts = true
	var x routed
	x.frame(u, 800, 700)
	u.OpenEvent(u.evs.shown[0])
	x.frame(u, 800, 700)
	c := (*clips)[0]
	c.mu.Lock()
	c.pos = 2 * time.Second // the time shown isn't the bubble's
	c.mu.Unlock()
	x.frame(u, 800, 700)
	b, ok := boundsOf(&x, "Seek bar")
	if !ok {
		t.Fatal("no seek bar")
	}
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)), 0)
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	half := fmtDur((*clips)[0].dur / 2)
	n := 0
	for _, s := range u.lastTexts {
		if s == half {
			n++
		}
	}
	if n == 0 {
		t.Fatalf("texts %q: no time bubble %q over the middle of the bar", u.lastTexts, half)
	}
}
