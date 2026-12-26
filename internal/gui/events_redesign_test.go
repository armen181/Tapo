package gui

import (
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func TestFilterKind(t *testing.T) {
	evs := []tapo.Event{evAt("1", "D1", "A", "MOTION"), evAt("2", "D1", "A", "MOTION", "PD"), evAt("3", "D2", "B", "MOTION")}
	if got := filterKind(evs, kindPerson); len(got) != 1 || got[0].ID != "2" {
		t.Fatalf("person %v", got)
	}
	if got := filterKind(evs, kindMotion); len(got) != 2 {
		t.Fatalf("motion %v", got)
	}
	if got := filterKind(evs, kindAll); len(got) != 3 {
		t.Fatalf("all %v", got)
	}
}

// clipEvents is the Events screen with fake clips; it returns the clips made.
func clipEvents(t *testing.T, n int) (*UI, *fakeEvents, *[]*fakeClip) {
	t.Helper()
	u, _, fe := eventsUI(t, n)
	var clips []*fakeClip
	u.d.NewClip = func(e tapo.Event) Clip {
		c := &fakeClip{dur: 16 * time.Second, pos: 8 * time.Second}
		clips = append(clips, c)
		return c
	}
	u.ShowEvents()
	u.Drain()
	return u, fe, &clips
}

func TestEvents_SplitSelectsAndPlays(t *testing.T) {
	u, _, clips := clipEvents(t, 10)
	frame(u, 1280, 800)
	items := u.evs.items
	u.rowButton(items[2].ID).Click() // has a clip (even index)
	frame(u, 1280, 800)
	if u.Screen() != ScreenEvents || u.evs.sel != items[2].ID || len(*clips) != 1 || (*clips)[0].plays != 1 {
		t.Fatalf("screen %v sel %q clips %d", u.Screen(), u.evs.sel, len(*clips))
	}
	u.rowButton(items[4].ID).Click()
	frame(u, 1280, 800)
	if len(*clips) != 2 || (*clips)[0].closes != 1 || u.evs.sel != items[4].ID {
		t.Fatalf("clips %d first closed %d sel %q", len(*clips), (*clips)[0].closes, u.evs.sel)
	}
	u.ShowCameras()
	if (*clips)[1].closes != 1 {
		t.Fatal("leaving Events must stop the detail clip")
	}
}

func TestEvents_NarrowOpensScreen(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	frame(u, 800, 700)
	u.rowButton(u.evs.items[1].ID).Click()
	frame(u, 800, 700)
	if u.Screen() != ScreenEvent || u.ev.e.ID != u.evs.items[1].ID {
		t.Fatalf("screen %v event %q", u.Screen(), u.ev.e.ID)
	}
}

func TestEvents_NarrowingStopsDetailClip(t *testing.T) {
	u, _, clips := clipEvents(t, 10)
	frame(u, 1280, 800)
	u.rowButton(u.evs.items[0].ID).Click()
	frame(u, 1280, 800)
	frame(u, 800, 700)
	if len(*clips) != 1 || (*clips)[0].closes != 1 || u.evs.sel != u.evs.items[0].ID {
		t.Fatalf("clips %d closes %d sel %q", len(*clips), (*clips)[0].closes, u.evs.sel)
	}
	frame(u, 1280, 800)
	if len(*clips) != 1 {
		t.Fatal("widening again started a clip without a pick")
	}
}

func TestEvents_KindChipsFilter(t *testing.T) {
	u, _, _ := clipEvents(t, 10)
	u.setEventKind(kindPerson)
	frame(u, 1280, 800)
	for _, e := range u.evs.shown {
		if tapo.KindLabel(e.Kinds) != "Person" {
			t.Fatalf("a %v event under Person", e.Kinds)
		}
	}
	if len(u.evs.shown) == 0 || len(u.evs.shown) == len(u.evs.items) {
		t.Fatalf("shown %d of %d", len(u.evs.shown), len(u.evs.items))
	}
}

func TestEvents_CameraMenu(t *testing.T) {
	u, fe, _ := clipEvents(t, 10)
	cs := u.d.Account.Cameras()
	frame(u, 1280, 800)
	u.openEventCameraMenu()
	if len(u.menu.items) != len(cs)+1 || !u.menu.items[0].Selected || u.menu.items[0].Label != "All cameras" {
		t.Fatalf("items %+v", u.menu.items)
	}
	u.chooseMenu(1)
	u.Drain()
	if l := fe.lists[len(fe.lists)-1]; len(l) != 1 || l[0] != cs[0].DeviceID {
		t.Fatalf("listed %v", l)
	}
}

func TestEvents_UpDownMovesSelection(t *testing.T) {
	u, _, clips := clipEvents(t, 10)
	var x routed
	x.frame(u, 1280, 800)
	first := u.rowButton(u.evs.items[0].ID)
	for i := 0; i < 30 && u.ringTag != first; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != first {
		t.Fatalf("Tab never reached the first event (ring on %v)", u.ringTag)
	}
	for i := 1; i <= 2; i++ {
		x.key(key.NameDownArrow, 0)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
		if u.evs.sel != u.evs.items[i].ID {
			t.Fatalf("Down %d: sel %q, want %q", i, u.evs.sel, u.evs.items[i].ID)
		}
	}
	if len(*clips) == 0 {
		t.Fatal("moving the selection in the split view plays the event")
	}
}

func TestEventPlayer_Keys(t *testing.T) {
	u, _, clips := clipEvents(t, 4)
	u.OpenEvent(u.evs.items[0]) // narrow (nothing drawn yet): its own screen
	var x routed
	x.frame(u, 800, 700)
	c := (*clips)[0]
	x.key(key.NameSpace, 0)
	x.frame(u, 800, 700)
	if c.State() != video.ClipPaused {
		t.Fatalf("Space: state %v", c.State())
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 800, 700)
	if c.Position() != 13*time.Second {
		t.Fatalf("→: at %v, want 13s", c.Position())
	}
	x.key(key.NameLeftArrow, 0)
	x.key(key.NameLeftArrow, 0)
	x.key(key.NameLeftArrow, 0)
	x.frame(u, 800, 700)
	if c.Position() != 0 {
		t.Fatalf("← ×3: at %v, want 0 (clamped)", c.Position())
	}
}

func TestEventPlayer_OpenLiveView(t *testing.T) {
	u, _, clips := clipEvents(t, 4)
	e := u.evs.items[0]
	u.OpenEvent(e)
	frame(u, 800, 700)
	u.ev.live.Click()
	frame(u, 800, 700)
	if u.Screen() != ScreenCamera || u.cameraID != e.DeviceID || (*clips)[0].closes != 1 {
		t.Fatalf("screen %v camera %s closes %d", u.Screen(), u.cameraID, (*clips)[0].closes)
	}
}

func TestOpenEvent_WideGoesToSplit(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	u.ShowCameras()
	frame(u, 1280, 800)
	e := someEvents(6)[2]
	u.OpenEvent(e)
	if u.Screen() != ScreenEvents || u.evs.sel != e.ID || u.ev.e.ID != e.ID {
		t.Fatalf("screen %v sel %q event %q", u.Screen(), u.evs.sel, u.ev.e.ID)
	}
}
