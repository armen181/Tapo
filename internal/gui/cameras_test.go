package gui

import (
	"image/color"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

type fakeRefresher struct {
	mu    sync.Mutex
	calls []string
}

func (r *fakeRefresher) Start(cams []tapo.Device) {
	r.mu.Lock()
	r.calls = append(r.calls, "start "+itoa(len(cams)))
	r.mu.Unlock()
}

func (r *fakeRefresher) Stop() {
	r.mu.Lock()
	r.calls = append(r.calls, "stop")
	r.mu.Unlock()
}

func (r *fakeRefresher) log() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}

// refreshUI is signed in on the cameras screen with a fake clock and refresher.
func refreshUI(t *testing.T) (*UI, *fakeAccount, *fakeFeeds, *clock, *fakeRefresher) {
	t.Helper()
	a := newFakeAccount(4)
	a.restoreErr = nil
	u, feeds := newTestUI(t, a)
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	r := &fakeRefresher{}
	u.d.Now, u.d.Refresher = c.now, r
	u.Start()
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen = %v", u.Screen())
	}
	return u, a, feeds, c, r
}

func TestHumanAgo(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second:            "just now",
		3 * time.Minute:             "3 min ago",
		2*time.Hour + 5*time.Minute: "2 h ago",
		49 * time.Hour:              "2 days ago",
	} {
		if got := humanAgo(d); got != want {
			t.Errorf("humanAgo(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestCamStatus(t *testing.T) {
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, time.Local)
	live := &fakeFeed{status: video.Status{State: video.Playing}}
	if s, ok := camStatus(live, now); !ok || s.Label != "Live" || s.Color != colLive || s.Icon == nil {
		t.Fatalf("playing: %+v %v", s, ok)
	}
	off := &fakeFeed{avail: video.Offline, availAt: time.Date(2026, 12, 26, 14, 32, 0, 0, time.Local)}
	if s, ok := camStatus(off, now); !ok || s.Label != "Offline · since 14:32" || s.Color != colOffline || s.Icon == nil {
		t.Fatalf("offline: %+v %v", s, ok)
	}
	off.availAt = now.Add(-30 * time.Hour)
	if s, _ := camStatus(off, now); s.Label != "Offline · since Fri 25 Dec" {
		t.Fatalf("offline since an earlier day: %q", s.Label)
	}
	if _, ok := camStatus(&fakeFeed{}, now); ok {
		t.Fatal("unknown camera got a status")
	}
}

func TestCameras_RefresherLifecycle(t *testing.T) {
	u, a, _, _, r := refreshUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Back()
	if got, want := r.log(), []string{"start 4", "stop", "start 4"}; !slices.Equal(got, want) {
		t.Fatalf("refresher calls %v, want %v", got, want)
	}
	u.SignOut()
	u.Drain()
	if got := r.log(); got[len(got)-1] != "stop" {
		t.Fatalf("signing out left the refresher running: %v", got)
	}
}

func TestCameras_DeviceRefresh(t *testing.T) {
	u, a, _, c, r := refreshUI(t)
	refreshes := func() int { return countCalls(a, "refresh") }
	if n := refreshes(); n != 0 {
		t.Fatalf("refreshed %d times right after restoring", n)
	}
	c.advance(2 * time.Minute)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Back() // back on cameras, last list fetch 2 min ago
	u.Drain()
	if n := refreshes(); n != 1 {
		t.Fatalf("entering cameras: %d refreshes, want 1", n)
	}
	c.advance(4 * time.Minute)
	frame(u, 1280, 800)
	u.Drain()
	if n := refreshes(); n != 1 {
		t.Fatalf("4 min later: %d refreshes, want still 1", n)
	}
	a.mu.Lock()
	a.onRefresh = []tapo.Device{{DeviceID: "new-id", Alias: "garage", Model: "C210"}}
	a.mu.Unlock()
	c.advance(time.Minute)
	frame(u, 1280, 800)
	u.Drain()
	if n := refreshes(); n != 2 {
		t.Fatalf("5 min later: %d refreshes, want 2", n)
	}
	if got := r.log(); got[len(got)-1] != "start 5" {
		t.Fatalf("the refresher didn't get the new camera list: %v", got)
	}
}

func countCalls(a *fakeAccount, call string) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, c := range a.calls {
		if c == call {
			n++
		}
	}
	return n
}

func TestScreens_CamerasBadges(t *testing.T) {
	u, a, feeds, c, _ := refreshUI(t)
	now := c.now()
	live := feeds.feed(a.cams[0].DeviceID)
	live.status = video.Status{State: video.Playing}
	live.frame = testPicture(320, 180, color.RGBA{220, 120, 60, 255})
	live.thumbAt = now
	off := feeds.feed(a.cams[2].DeviceID)
	off.avail, off.availAt = video.Offline, now
	off.thumb, off.thumbAt = testPicture(320, 180, color.RGBA{90, 90, 110, 255}), now.Add(-3*time.Hour)
	recent := feeds.feed(a.cams[3].DeviceID)
	recent.thumb, recent.thumbAt = testPicture(320, 180, color.RGBA{60, 160, 220, 255}), now.Add(-3*time.Minute)
	shoot(t, u, 1280, 800, "cameras-badges")
}

type activeRefresher struct {
	fakeRefresher
	active func() bool
}

func (r *activeRefresher) SetActive(f func() bool) { r.active = f }

func TestCameras_RefresherActiveWhileDrawn(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	u, _ := newTestUI(t, a)
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	r := &activeRefresher{}
	u.d.Now, u.d.Refresher = c.now, r
	u.connectRefresher()
	if r.active == nil {
		t.Fatal("the refresher wasn't told how to know the window is drawn")
	}
	frame(u, 1280, 800)
	if !r.active() {
		t.Fatal("inactive right after a frame")
	}
	c.advance(2 * time.Minute) // no frames: minimised or hidden
	if r.active() {
		t.Fatal("still active after 2 minutes without a frame")
	}
}
