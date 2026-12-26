package events

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// Two events share the newest timestamp before start: neither is new.
func TestPoller_BaselineSameTimestamp(t *testing.T) {
	s, c, _ := setup(0)
	c.events = []tapo.Event{{ID: "a", DeviceID: "D1", Time: t0}, {ID: "b", DeviceID: "D2", Time: t0}}
	var mu sync.Mutex
	var got [][]string
	p := s.Poller(10*time.Millisecond, collect(&mu, &got))
	p.Start()
	time.Sleep(80 * time.Millisecond)
	p.Stop()
	if len(got) != 0 {
		t.Fatalf("alerted old events: %v", got)
	}
}

// An event becomes visible after a newer one was already reported.
func TestPoller_LateArrivalAlerts(t *testing.T) {
	s, c, _ := setup(1) // e0 at t0
	now := t0
	var nowMu sync.Mutex
	s.now = func() time.Time { nowMu.Lock(); defer nowMu.Unlock(); return now }
	var mu sync.Mutex
	var got [][]string
	p := s.Poller(10*time.Millisecond, collect(&mu, &got))
	p.Start()
	defer p.Stop()
	time.Sleep(40 * time.Millisecond)
	nowMu.Lock()
	now = t0.Add(time.Minute)
	nowMu.Unlock()
	c.add(tapo.Event{ID: "B", DeviceID: "D2", Time: t0.Add(30 * time.Second)})
	time.Sleep(50 * time.Millisecond)
	// camera D1's event at t0+20s shows up later (slower upload)
	c.mu.Lock()
	c.events = append([]tapo.Event{c.events[0], {ID: "A", DeviceID: "D1", Time: t0.Add(20 * time.Second)}}, c.events[1:]...)
	c.mu.Unlock()
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	t.Logf("alerts: %v", got)
	found := false
	for _, b := range got {
		for _, id := range b {
			if id == "A" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("event A never reported: %v", got)
	}
}

type stuckCloud struct{ *fakeCloud }

func (c stuckCloud) Events(ctx context.Context, s *tapo.Session, base string, ids []string, start, end time.Time, n int, from string) (tapo.EventPage, error) {
	return tapo.EventPage{Events: []tapo.Event{{ID: "same", Time: t0}}, Next: "x"}, nil // the cursor never moves
}

func TestFetch_StopsWhenCursorStuck(t *testing.T) {
	_, c, k := setup(0)
	s := New(stuckCloud{c}, k, func() time.Time { return t0 })
	done := make(chan struct{})
	go func() { _, _, _ = s.List(context.Background(), nil, time.Time{}, 10); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("paging never ended with a stuck cursor")
	}
}
