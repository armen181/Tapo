package gui

import (
	"testing"

	"gioui.org/io/key"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func TestLiveSummary(t *testing.T) {
	cs := cams("a", "b", "c")
	if got := liveSummary(cs, func(d tapo.Device) bool { return d.DeviceID != "c" }); got != "3 cameras · 2 online" {
		t.Fatalf("%q", got)
	}
	if got := liveSummary(cs[:1], func(tapo.Device) bool { return true }); got != "1 camera · 1 online" {
		t.Fatalf("%q", got)
	}
}

func TestLive_OnlineCountsKnownOffline(t *testing.T) {
	u, a, feeds := signedInUI(t, 3)
	feeds.feed(a.cams[2].DeviceID).avail = video.Offline
	if got := u.liveSummaryNow(); got != "3 cameras · 2 online" {
		t.Fatalf("%q", got)
	}
}

func TestLive_ViewSwitchRemembered(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.pickLiveView(1)
	if u.Screen() != ScreenGrid || u.d.Settings.LiveView != "grid" {
		t.Fatalf("screen %v view %q", u.Screen(), u.d.Settings.LiveView)
	}
	u.ShowEvents()
	u.goDest(DestLive)
	if u.Screen() != ScreenGrid {
		t.Fatalf("Live returned to %v", u.Screen())
	}
	u.pickLiveView(0)
	if u.Screen() != ScreenCameras || u.d.Settings.LiveView != "cameras" {
		t.Fatalf("screen %v view %q", u.Screen(), u.d.Settings.LiveView)
	}
}

func TestLive_TileArrowKeys(t *testing.T) {
	u, a, _ := signedInUI(t, 10)
	u.d.Settings.HideSidebar = true
	var x routed
	x.frame(u, 1280, 800) // content 1280 dp: 4 tiles a row
	first := u.cardButton(a.cams[0].DeviceID)
	for i := 0; i < 20 && u.ringTag != first; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != first {
		t.Fatalf("Tab never reached the first tile (ring on %v)", u.ringTag)
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.ringTag != u.cardButton(a.cams[1].DeviceID) {
		t.Fatalf("Right: ring on %v, want tile 2", u.ringTag)
	}
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.ringTag != u.cardButton(a.cams[5].DeviceID) {
		t.Fatalf("Down: ring on %v, want tile 6", u.ringTag)
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCamera || u.cameraID != a.cams[5].DeviceID {
		t.Fatalf("Enter: screen %v camera %s", u.Screen(), u.cameraID)
	}
}

func TestLive_RecentStrip(t *testing.T) {
	u, _, fe := eventsUI(t, 20)
	u.ShowGrid() // leave and re-enter Live: the strip reloads
	u.ShowCameras()
	u.Drain()
	frame(u, 1280, 800)
	if len(u.recent.items) != 12 || !u.recent.drawn {
		t.Fatalf("items %d drawn %v", len(u.recent.items), u.recent.drawn)
	}
	if l := fe.lists[len(fe.lists)-1]; l != nil {
		t.Fatalf("the strip lists all cameras, got %v", l)
	}
	frame(u, 1280, 500) // too low for the strip
	if u.recent.drawn {
		t.Fatal("drawn in a 500 dp high window")
	}
	frame(u, 500, 800) // compact width
	if u.recent.drawn {
		t.Fatal("drawn in a compact window")
	}
	u.OpenEvent(u.recent.items[3])
	if u.ev.e.ID != fe.events[3].ID {
		t.Fatalf("opened %s, want %s", u.ev.e.ID, fe.events[3].ID)
	}
}

func TestLive_RecentHiddenWithoutEvents(t *testing.T) {
	u, _, _ := eventsUI(t, 0)
	u.ShowGrid() // leave and re-enter Live: the strip reloads
	u.ShowCameras()
	u.Drain()
	frame(u, 1280, 800)
	if u.recent.drawn {
		t.Fatal("an empty strip was drawn")
	}
}

func TestLive_RecentReloadsOnAlert(t *testing.T) {
	u, a, fe := eventsUI(t, 5)
	u.ShowGrid() // leave and re-enter Live: the strip reloads
	u.ShowCameras()
	u.Drain()
	n := len(fe.lists)
	u.handleNewEvents([]tapo.Event{evAt("new", a.cams[0].DeviceID, "x", "MOTION")})
	u.Drain()
	if len(fe.lists) != n+1 {
		t.Fatalf("lists %d → %d: a new alert on Live reloads the strip", n, len(fe.lists))
	}
}
