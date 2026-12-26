package events

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

var t0 = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

type fakeKeeper struct {
	mu      sync.Mutex
	s       *tapo.Session
	renewed int
}

func (k *fakeKeeper) Session() *tapo.Session { k.mu.Lock(); defer k.mu.Unlock(); return k.s }
func (k *fakeKeeper) Renew(_ context.Context, used *tapo.Session) (*tapo.Session, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.renewed++
	if k.s == used {
		k.s = &tapo.Session{Token: used.Token + "+"}
	}
	return k.s, nil
}

// fakeCloud serves events (newest first) with index cursors.
type fakeCloud struct {
	mu        sync.Mutex
	events    []tapo.Event
	expired   string // this token gets an auth error
	snapshots int
	urlCalls  int
}

func (c *fakeCloud) add(e tapo.Event) {
	c.mu.Lock()
	c.events = append([]tapo.Event{e}, c.events...) // newest first
	c.mu.Unlock()
}

func (c *fakeCloud) EventsURL(_ context.Context, s *tapo.Session) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.urlCalls++
	if s.Token == c.expired {
		return "", &tapo.APIError{Code: -5001}
	}
	return "https://care.example", nil
}

func (c *fakeCloud) Events(_ context.Context, s *tapo.Session, base string, ids []string, start, end time.Time, n int, from string) (tapo.EventPage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s.Token == c.expired {
		return tapo.EventPage{}, &tapo.APIError{Code: -5001}
	}
	var match []tapo.Event
	for _, e := range c.events {
		if e.Time.Before(start) || e.Time.After(end) || (len(ids) > 0 && !slices.Contains(ids, e.DeviceID)) {
			continue
		}
		match = append(match, e)
	}
	i := 0
	if from != "" && from != "0-0" {
		i, _ = strconv.Atoi(from)
	}
	if i >= len(match) {
		return tapo.EventPage{}, nil
	}
	j := min(i+n, len(match))
	page := tapo.EventPage{Events: match[i:j]}
	if j < len(match) {
		page.Next = strconv.Itoa(j)
	}
	return page, nil
}

func (c *fakeCloud) Snapshot(_ context.Context, m tapo.Media) ([]byte, error) {
	c.mu.Lock()
	c.snapshots++
	c.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	img.Set(0, 0, color.RGBA{1, 2, 3, 255})
	var b bytes.Buffer
	_ = jpeg.Encode(&b, img, nil)
	return b.Bytes(), nil
}

func ev(i int, cam string) tapo.Event {
	return tapo.Event{ID: "e" + strconv.Itoa(i), DeviceID: cam, Time: t0.Add(-time.Duration(i) * time.Minute), Snapshot: tapo.Media{URL: "https://s/" + strconv.Itoa(i)}}
}

func setup(n int) (*Service, *fakeCloud, *fakeKeeper) {
	c := &fakeCloud{}
	for i := 0; i < n; i++ {
		c.events = append(c.events, ev(i, "D1"))
	}
	k := &fakeKeeper{s: &tapo.Session{Token: "tok"}}
	return New(c, k, func() time.Time { return t0 }), c, k
}

func TestEvents_PagesWithoutGapsOrRepeats(t *testing.T) {
	s, _, _ := setup(35)
	var all []string
	before := time.Time{}
	for round := 0; round < 6; round++ {
		got, next, err := s.List(context.Background(), nil, before, 10)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range got {
			all = append(all, e.ID)
		}
		if len(got) == 0 {
			break
		}
		before = next
	}
	if len(all) != 35 {
		t.Fatalf("got %d events: %v", len(all), all)
	}
	for i, id := range all {
		if id != "e"+strconv.Itoa(i) {
			t.Fatalf("event %d is %s: a gap or a repeat", i, id)
		}
	}
}

func TestEvents_CameraFilter(t *testing.T) {
	s, c, _ := setup(0)
	c.events = []tapo.Event{ev(0, "D1"), ev(1, "D2"), ev(2, "D1")}
	got, _, _ := s.List(context.Background(), []string{"D2"}, time.Time{}, 10)
	if len(got) != 1 || got[0].ID != "e1" {
		t.Fatalf("filtered %v", got)
	}
}

func TestEvents_RenewsOnAuthError(t *testing.T) {
	s, c, k := setup(3)
	c.expired = "tok"
	got, _, err := s.List(context.Background(), nil, time.Time{}, 10)
	if err != nil || len(got) != 3 || k.renewed != 1 {
		t.Fatalf("events %d err %v renewed %d", len(got), err, k.renewed)
	}
}

func TestEvents_SnapshotCached(t *testing.T) {
	s, c, _ := setup(0)
	ctx := context.Background()
	if img, err := s.Snapshot(ctx, ev(1, "D1")); err != nil || img.Bounds().Dx() != 8 {
		t.Fatalf("snapshot %v %v", img, err)
	}
	_, _ = s.Snapshot(ctx, ev(1, "D1"))
	if c.snapshots != 1 {
		t.Fatalf("%d downloads for one picture", c.snapshots)
	}
	for i := 2; i <= cacheSize+1; i++ {
		_, _ = s.Snapshot(ctx, ev(i, "D1"))
	}
	_, _ = s.Snapshot(ctx, ev(1, "D1")) // evicted by then
	if c.snapshots != cacheSize+2 {
		t.Fatalf("%d downloads, want %d (the oldest picture was evicted)", c.snapshots, cacheSize+2)
	}
}

func collect(mu *sync.Mutex, got *[][]string) func([]tapo.Event) {
	return func(es []tapo.Event) {
		var ids []string
		for _, e := range es {
			ids = append(ids, e.ID)
		}
		mu.Lock()
		*got = append(*got, ids)
		mu.Unlock()
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestPoller_FirstPollIsBaseline(t *testing.T) {
	s, _, _ := setup(3)
	var mu sync.Mutex
	var got [][]string
	p := s.Poller(10*time.Millisecond, collect(&mu, &got))
	p.Start()
	time.Sleep(80 * time.Millisecond)
	p.Stop()
	if len(got) != 0 {
		t.Fatalf("alerts for old events: %v", got)
	}
}

func TestPoller_NewOnlyOnce(t *testing.T) {
	s, c, _ := setup(3)
	now := t0
	var nowMu sync.Mutex
	s.now = func() time.Time { nowMu.Lock(); defer nowMu.Unlock(); return now }
	var mu sync.Mutex
	var got [][]string
	p := s.Poller(10*time.Millisecond, collect(&mu, &got))
	p.Start()
	defer p.Stop()
	time.Sleep(40 * time.Millisecond) // baseline taken
	nowMu.Lock()
	now = t0.Add(2 * time.Minute)
	nowMu.Unlock()
	c.add(tapo.Event{ID: "x", DeviceID: "D1", Time: t0.Add(time.Minute)})
	waitFor(t, "x", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	time.Sleep(50 * time.Millisecond) // more polls: x must not come again
	c.add(tapo.Event{ID: "y", DeviceID: "D1", Time: t0.Add(90 * time.Second)})
	c.add(tapo.Event{ID: "z", DeviceID: "D1", Time: t0.Add(110 * time.Second)})
	waitFor(t, "y and z", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 2 })
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(got[0], []string{"x"}) || !slices.Equal(got[1], []string{"y", "z"}) {
		t.Fatalf("alerts %v, want [[x] [y z]] (each once, oldest first)", got)
	}
}

func TestPoller_StopIsClean(t *testing.T) {
	s, c, _ := setup(1)
	var mu sync.Mutex
	var got [][]string
	p := s.Poller(10*time.Millisecond, collect(&mu, &got))
	p.Start()
	time.Sleep(30 * time.Millisecond)
	p.Stop()
	c.add(tapo.Event{ID: "late", DeviceID: "D1", Time: t0})
	time.Sleep(50 * time.Millisecond)
	if len(got) != 0 {
		t.Fatalf("polled after Stop: %v", got)
	}
}
