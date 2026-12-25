package video

import (
	"context"
	"sync"
	"time"

	"tapo-go/internal/tapo"
)

// RefreshFeed is the part of a feed the refresher uses.
type RefreshFeed interface {
	Acquire()
	ReleaseNow()
	Status() Status
	ThumbTime() time.Time
}

// Refresher keeps camera pictures fresh while the cameras screen is shown:
// it visits cameras whose picture is missing or older than maxAge, one at a
// time, holding each stream until the first frame, a failure, or visit, and
// closing it at once afterwards.
type Refresher struct {
	get    func(tapo.Device) RefreshFeed
	maxAge time.Duration
	visit  time.Duration
	now    func() time.Time

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}
}

// NewRefresher returns a stopped refresher.
func NewRefresher(get func(tapo.Device) RefreshFeed, maxAge, visit time.Duration, now func() time.Time) *Refresher {
	return &Refresher{get: get, maxAge: maxAge, visit: visit, now: now}
}

// Start (re)starts refreshing these cameras.
func (r *Refresher) Start(cams []tapo.Device) {
	r.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	r.mu.Lock()
	r.cancel, r.done = cancel, done
	r.mu.Unlock()
	go r.loop(ctx, append([]tapo.Device(nil), cams...), done)
}

// Stop ends refreshing; the camera being visited is released first.
func (r *Refresher) Stop() {
	r.mu.Lock()
	cancel, done := r.cancel, r.done
	r.cancel, r.done = nil, nil
	r.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (r *Refresher) loop(ctx context.Context, cams []tapo.Device, done chan struct{}) {
	defer close(done)
	for {
		var nextDue time.Time
		for _, d := range cams {
			if ctx.Err() != nil {
				return
			}
			f := r.get(d)
			if t := f.ThumbTime(); !t.IsZero() && r.now().Sub(t) < r.maxAge {
				if due := t.Add(r.maxAge); nextDue.IsZero() || due.Before(nextDue) {
					nextDue = due
				}
				continue
			}
			r.visitOne(ctx, f)
		}
		// Each camera at most once per pass; then rest until the oldest
		// picture is due again (at least a minute, at most maxAge).
		wait := r.maxAge
		if !nextDue.IsZero() {
			wait = min(max(nextDue.Sub(r.now()), time.Minute), r.maxAge)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (r *Refresher) visitOne(ctx context.Context, f RefreshFeed) {
	f.Acquire()
	defer f.ReleaseNow() // close the stream at once: one relay at a time
	deadline := time.After(r.visit)
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-deadline:
			return
		case <-tick.C:
			if st := f.Status().State; st == Playing || st == Failed {
				return
			}
		}
	}
}
