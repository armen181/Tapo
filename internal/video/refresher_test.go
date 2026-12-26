package video

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// fakeRefreshFeed: reaches Playing shortly after Acquire when playable.
type fakeRefreshFeed struct {
	name     string
	playable bool
	failing  bool // Failed (a temporary error) right after Acquire
	offline  bool // reports Offline right after Acquire
	thumb    time.Time
	active   *atomic.Int32 // shared: feeds acquired right now
	maxSeen  *atomic.Int32
	log      *[]string
	logMu    *sync.Mutex

	mu       sync.Mutex
	acquired int
	released int
	since    time.Time
	heldFor  time.Duration
}

func (f *fakeRefreshFeed) Acquire() {
	f.mu.Lock()
	f.acquired++
	f.since = time.Now()
	f.mu.Unlock()
	n := f.active.Add(1)
	for {
		m := f.maxSeen.Load()
		if n <= m || f.maxSeen.CompareAndSwap(m, n) {
			break
		}
	}
	f.logMu.Lock()
	*f.log = append(*f.log, f.name)
	f.logMu.Unlock()
}

func (f *fakeRefreshFeed) ReleaseNow() {
	f.mu.Lock()
	f.released++
	f.heldFor = time.Since(f.since)
	f.mu.Unlock()
	f.active.Add(-1)
}

func (f *fakeRefreshFeed) Status() Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.playable && f.acquired > f.released && time.Since(f.since) > 20*time.Millisecond {
		return Status{State: Playing}
	}
	if (f.failing || f.offline) && f.acquired > f.released {
		return Status{State: Failed}
	}
	return Status{State: Connecting}
}

func (f *fakeRefreshFeed) ThumbTime() time.Time { return f.thumb }

func (f *fakeRefreshFeed) Availability() (Availability, time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.offline && f.acquired > 0 {
		return Offline, time.Now()
	}
	return Unknown, time.Time{}
}

func (f *fakeRefreshFeed) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.acquired, f.released
}

type refreshFixture struct {
	feeds  map[string]*fakeRefreshFeed
	cams   []tapo.Device
	log    []string
	logMu  sync.Mutex
	active atomic.Int32
	max    atomic.Int32
}

func newRefreshFixture(playable bool, thumbs map[string]time.Time) *refreshFixture {
	fx := &refreshFixture{feeds: map[string]*fakeRefreshFeed{}}
	for _, name := range []string{"A", "B", "C"} {
		fx.cams = append(fx.cams, tapo.Device{DeviceID: name})
		fx.feeds[name] = &fakeRefreshFeed{name: name, playable: playable, thumb: thumbs[name],
			active: &fx.active, maxSeen: &fx.max, log: &fx.log, logMu: &fx.logMu}
	}
	return fx
}

func (fx *refreshFixture) get(d tapo.Device) RefreshFeed { return fx.feeds[d.DeviceID] }

func (fx *refreshFixture) visited() []string {
	fx.logMu.Lock()
	defer fx.logMu.Unlock()
	return append([]string(nil), fx.log...)
}

func TestRefresher_VisitsStaleOnly(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	fx := newRefreshFixture(true, map[string]time.Time{"A": now, "B": now.Add(-11 * time.Minute)})
	r := NewRefresher(fx.get, 10*time.Minute, time.Second, func() time.Time { return now })
	r.Start(fx.cams)
	eventually(t, 3*time.Second, "B and C visited", func() bool { return len(fx.visited()) >= 2 })
	r.Stop()
	if v := fx.visited(); v[0] != "B" || v[1] != "C" || len(v) != 2 {
		t.Fatalf("visited %v, want [B C]", v)
	}
	if a, _ := fx.feeds["A"].counts(); a != 0 {
		t.Fatal("fresh camera A was visited")
	}
	for _, n := range []string{"B", "C"} {
		if a, r := fx.feeds[n].counts(); a != 1 || r != 1 {
			t.Fatalf("%s acquired %d released %d", n, a, r)
		}
	}
}

func TestRefresher_OneAtATime(t *testing.T) {
	fx := newRefreshFixture(false, nil) // never plays: each visit runs to its limit
	r := NewRefresher(fx.get, 10*time.Minute, 60*time.Millisecond, time.Now)
	r.Start(fx.cams)
	eventually(t, 3*time.Second, "all visited", func() bool { return len(fx.visited()) >= 3 })
	r.Stop()
	if m := fx.max.Load(); m != 1 {
		t.Fatalf("%d streams at once, want 1", m)
	}
	for n, f := range fx.feeds {
		if a, r := f.counts(); a != r {
			t.Fatalf("%s acquired %d released %d", n, a, r)
		}
	}
}

func TestRefresher_StopReleases(t *testing.T) {
	fx := newRefreshFixture(false, nil)
	r := NewRefresher(fx.get, 10*time.Minute, 5*time.Second, time.Now)
	r.Start(fx.cams)
	eventually(t, time.Second, "a visit", func() bool { return len(fx.visited()) == 1 })
	r.Stop()
	if a, rel := fx.feeds["A"].counts(); a != 1 || rel != 1 {
		t.Fatalf("A acquired %d released %d after Stop", a, rel)
	}
	time.Sleep(100 * time.Millisecond)
	if v := fx.visited(); len(v) != 1 {
		t.Fatalf("kept visiting after Stop: %v", v)
	}
}

func (f *fakeRefreshFeed) held() time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.heldFor
}

func TestRefresher_KeepsVisitingAfterTemporaryFailure(t *testing.T) {
	fx := newRefreshFixture(false, nil)
	fx.feeds["A"].failing = true // a temporary refusal: the feed retries by itself
	fx.feeds["B"].offline = true // the relay said offline: nothing to wait for
	r := NewRefresher(fx.get, 10*time.Minute, 300*time.Millisecond, time.Now)
	r.Start(fx.cams[:2])
	eventually(t, 3*time.Second, "both visited", func() bool { _, rel := fx.feeds["B"].counts(); return rel == 1 })
	r.Stop()
	if h := fx.feeds["A"].held(); h < 250*time.Millisecond {
		t.Fatalf("A held %v: a temporary failure ended the visit early", h)
	}
	if h := fx.feeds["B"].held(); h > 200*time.Millisecond {
		t.Fatalf("B held %v: an offline camera should end the visit at once", h)
	}
}

func TestRefresher_PausesWhenInactive(t *testing.T) {
	fx := newRefreshFixture(true, nil)
	var active atomic.Bool
	r := NewRefresher(fx.get, 10*time.Minute, time.Second, time.Now)
	r.SetActive(active.Load)
	r.pollEvery = 20 * time.Millisecond
	r.Start(fx.cams)
	time.Sleep(200 * time.Millisecond)
	if v := fx.visited(); len(v) != 0 {
		t.Fatalf("visited %v while the window wasn't drawn", v)
	}
	active.Store(true)
	eventually(t, 3*time.Second, "visits after becoming active", func() bool { return len(fx.visited()) == 3 })
	r.Stop()
}
