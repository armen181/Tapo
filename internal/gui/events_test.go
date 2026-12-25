package gui

import (
	"image/color"
	"strconv"
	"testing"
	"time"

	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

var evNow = time.Date(2026, 12, 25, 21, 40, 0, 0, time.Local)

func someEvents(n int) []tapo.Event {
	var out []tapo.Event
	for i := 0; i < n; i++ {
		e := tapo.Event{ID: "e" + strconv.Itoa(i), DeviceID: "Padest-id", Camera: "Padest", Kinds: []string{"MOTION"},
			Time: evNow.Add(-time.Duration(i) * 97 * time.Minute)}
		if i%2 == 0 {
			e.Kinds = []string{"MOTION", "PD"}
			e.Clip = &tapo.Clip{StreamURL: "https://v.example/s.m3u8", Duration: 16 * time.Second}
		}
		if i%3 == 1 {
			e.DeviceID, e.Camera = "mejtex-id", "mejtex"
		}
		out = append(out, e)
	}
	return out
}

func eventsUI(t *testing.T, n int) (*UI, *fakeAccount, *fakeEvents) {
	t.Helper()
	u, a, _ := signedInUI(t, 10)
	fe := &fakeEvents{events: someEvents(n)}
	u.d.Events = func() Events { return fe }
	u.d.Now = func() time.Time { return evNow }
	return u, a, fe
}

func TestDayLabel(t *testing.T) {
	for at, want := range map[time.Time]string{
		evNow.Add(-time.Hour):                           "Today",
		evNow.Add(-22 * time.Hour):                      "Yesterday",
		time.Date(2026, 12, 23, 9, 0, 0, 0, time.Local): "Wed 23 Dec",
	} {
		if got := dayLabel(at, evNow); got != want {
			t.Errorf("dayLabel(%v) = %q, want %q", at, got, want)
		}
	}
}

func TestEventsScreen_LoadsAndGroups(t *testing.T) {
	u, _, fe := eventsUI(t, 40)
	u.ShowEvents()
	u.Drain()
	if len(u.evs.items) != 30 || len(fe.lists) != 1 || fe.lists[0] != nil {
		t.Fatalf("items %d lists %v", len(u.evs.items), fe.lists)
	}
	rows := eventRows(u.evs.items, evNow)
	if rows[0].header != "Today" || rows[1].event == nil {
		t.Fatalf("first rows %+v", rows[:2])
	}
	headers := 0
	for _, r := range rows {
		if r.header != "" {
			headers++
		}
	}
	if headers < 3 {
		t.Fatalf("%d day groups for 30 events over ~2 days", headers)
	}
	u.setEventFilter("mejtex-id")
	u.Drain()
	if last := fe.lists[len(fe.lists)-1]; len(last) != 1 || last[0] != "mejtex-id" {
		t.Fatalf("filter asked for %v", last)
	}
	for _, e := range u.evs.items {
		if e.DeviceID != "mejtex-id" {
			t.Fatalf("filtered list has %s", e.Camera)
		}
	}
}

func TestEventsScreen_LoadMore(t *testing.T) {
	u, _, fe := eventsUI(t, 35)
	u.ShowEvents()
	u.Drain()
	oldest := u.evs.items[len(u.evs.items)-1].Time
	u.loadMoreEvents()
	u.Drain()
	if !fe.befores[len(fe.befores)-1].Equal(oldest) || len(u.evs.items) != 35 || u.evs.more {
		t.Fatalf("before %v (want %v) items %d more %v", fe.befores[len(fe.befores)-1], oldest, len(u.evs.items), u.evs.more)
	}
}

func TestEventsScreen_SnapshotsLazyBounded(t *testing.T) {
	u, _, fe := eventsUI(t, 60)
	fe.snapGate = make(chan struct{})
	u.ShowEvents()
	u.Drain()
	for i := 0; i < 5; i++ {
		frame(u, 1280, 800)
	}
	fe.mu.Lock()
	asked, flight := len(fe.snaps), fe.maxFlight
	fe.mu.Unlock()
	close(fe.snapGate)
	u.Drain()
	if asked == 0 || asked > maxSnapLoads || flight > maxSnapLoads {
		t.Fatalf("pictures asked %d, at once %d: only visible rows, at most %d at a time", asked, flight, maxSnapLoads)
	}
}

func TestEventPlayer_PlaysAndCloses(t *testing.T) {
	u, _, _ := eventsUI(t, 4)
	var made []tapo.Event
	clip := &fakeClip{dur: 16 * time.Second}
	u.d.NewClip = func(e tapo.Event) Clip { made = append(made, e); return clip }
	u.ShowEvents()
	u.Drain()
	u.OpenEvent(u.evs.items[0])
	if u.Screen() != ScreenEvent || len(made) != 1 || clip.plays != 1 {
		t.Fatalf("screen %v clips %d plays %d", u.Screen(), len(made), clip.plays)
	}
	u.toggleClip()
	if clip.State() != video.ClipPaused {
		t.Fatal("pause didn't pause")
	}
	u.seekClip(0.5)
	if clip.Position() != 8*time.Second {
		t.Fatalf("seek to half: %v", clip.Position())
	}
	u.Back()
	if u.Screen() != ScreenEvents || clip.closes != 1 {
		t.Fatalf("screen %v closes %d", u.Screen(), clip.closes)
	}
}

func TestEventPlayer_NoClip(t *testing.T) {
	u, _, fe := eventsUI(t, 4)
	called := false
	u.d.NewClip = func(tapo.Event) Clip { called = true; return &fakeClip{} }
	u.ShowEvents()
	u.Drain()
	u.OpenEvent(u.evs.items[1]) // odd ones have no clip
	frame(u, 1280, 800)
	u.Drain()
	if called {
		t.Fatal("a clip was opened for an event without video")
	}
	fe.mu.Lock()
	defer fe.mu.Unlock()
	if len(fe.snaps) == 0 || fe.snaps[len(fe.snaps)-1] != "e1" {
		t.Fatalf("snapshots %v: the picture is shown instead", fe.snaps)
	}
}

func TestEventsBadge(t *testing.T) {
	u, _, _ := eventsUI(t, 4)
	u.newEvents = 3
	u.ShowEvents()
	if u.newEvents != 0 {
		t.Fatal("opening Events didn't clear the badge")
	}
}

func TestScreens_Events(t *testing.T) {
	u, _, _ := eventsUI(t, 40)
	clip := &fakeClip{dur: 16 * time.Second, pos: 5 * time.Second, frame: testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), state: video.ClipPlaying}
	u.d.NewClip = func(tapo.Event) Clip { return clip }
	u.newEvents = 3
	shoot(t, u, 1280, 800, "events-badge")
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	u.Drain()
	shoot(t, u, 1280, 800, "events")
	shoot(t, u, 400, 800, "events-400")
	u.OpenEvent(u.evs.items[0])
	shoot(t, u, 1280, 800, "event-playing")
	clip.state = video.ClipPaused
	shoot(t, u, 1280, 800, "event-paused")
	u.Back()
	u.OpenEvent(u.evs.items[1])
	frame(u, 1280, 800)
	u.Drain()
	shoot(t, u, 1280, 800, "event-noclip")
	u.Back()
	u.setEventFilter("varot_durs-id") // no events for it
	u.Drain()
	shoot(t, u, 1280, 800, "events-empty")
}
