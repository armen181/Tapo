package gui

import (
	"context"
	"errors"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// A notification for a new event clicked while another event's clip plays.
func TestEvent_OpenAnotherWhilePlaying(t *testing.T) {
	u, _, _ := eventsUI(t, 4)
	var clips []*fakeClip
	u.d.NewClip = func(e tapo.Event) Clip { c := &fakeClip{dur: 16 * time.Second}; clips = append(clips, c); return c }
	u.ShowEvents()
	u.Drain()
	u.OpenEvent(u.evs.items[2])
	u.OpenEvent(u.evs.items[0]) // the notification's event
	t.Logf("clips made %d, first closed %d, title event %s", len(clips), clips[0].closes, u.ev.e.ID)
	if len(clips) != 2 || clips[0].closes != 1 {
		t.Fatalf("the old clip keeps playing under the new event's title")
	}
}

// Notification click from the Cameras screen, then Back.
func TestEvents_BackFromNotificationReloads(t *testing.T) {
	u, _, _ := eventsUI(t, 10)
	u.d.NewClip = func(e tapo.Event) Clip { return &fakeClip{dur: 16 * time.Second} }
	e := someEvents(1)[0]
	u.OpenEvent(e) // from the Cameras screen
	u.Back()
	u.Drain()
	frame(u, 1280, 800)
	t.Logf("screen %v items %d loading %v", u.Screen(), len(u.evs.items), u.evs.loading)
	if len(u.evs.items) == 0 {
		t.Fatal("Events shows 'No events in the last 7 days'")
	}
}

// Snapshots drawn on the Events screen are kept for good in u.thumbs.
func TestEvents_PictureCachesBounded(t *testing.T) {
	u, _, _ := eventsUI(t, 300)
	u.ShowEvents()
	u.Drain()
	for i := 0; i < 9; i++ {
		u.loadMoreEvents()
		u.Drain()
	}
	for step := 0; step < 400; step++ {
		u.evs.list.Position.First = step
		u.evs.list.Position.Offset = 0
		frame(u, 1280, 800)
		u.Drain()
	}
	n := 0
	for k := range u.thumbs {
		if len(k) > 6 && k[:6] == "event:" {
			n++
		}
	}
	t.Logf("items %d, snaps kept %d, thumb caches %d", len(u.evs.items), len(u.evs.snaps), n)
	if n > maxSnaps {
		t.Fatalf("%d decoded+converted pictures kept (bound is %d)", n, maxSnaps)
	}
}

type flakyEvents struct {
	*fakeEvents
	mu   sync.Mutex
	fail bool
}

func (f *flakyEvents) Snapshot(ctx context.Context, e tapo.Event) (image.Image, error) {
	f.mu.Lock()
	fail := f.fail
	f.mu.Unlock()
	if fail {
		return nil, errors.New("network down")
	}
	return f.fakeEvents.Snapshot(ctx, e)
}

// A picture that failed once never loads again, even after reloading.
func TestEvents_FailedPictureRetried(t *testing.T) {
	u, _, fe := eventsUI(t, 4)
	fl := &flakyEvents{fakeEvents: fe, fail: true}
	u.d.Events = func() Events { return fl }
	u.ShowEvents()
	u.Drain()
	for i := 0; i < 4; i++ {
		frame(u, 1280, 800)
		u.Drain()
	}
	fl.mu.Lock()
	fl.fail = false
	fl.mu.Unlock()
	u.ShowCameras()
	u.ShowEvents() // reload
	u.Drain()
	for i := 0; i < 4; i++ {
		frame(u, 1280, 800)
		u.Drain()
	}
	loaded := 0
	for _, s := range u.evs.snaps {
		if s.img != nil {
			loaded++
		}
	}
	if loaded == 0 {
		t.Fatalf("no picture after the network came back and the list reloaded")
	}
}
