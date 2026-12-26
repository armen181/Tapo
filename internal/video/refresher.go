package video

import (
	"context"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// RefreshFeed is the part of a feed the refresher uses.
type RefreshFeed interface {
	Acquire()
	ReleaseNow()
	Status() Status
	ThumbTime() time.Time
	Availability() (Availability, time.Time)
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

	pollEvery time.Duration // how often a paused refresher looks again

	mu     sync.Mutex
	active func() bool // false: the window isn't drawn (minimised): pause
	cancel context.CancelFunc
	done   chan struct{}
}

// NewRefresher returns a stopped refresher.
func NewRefresher(get func(tapo.Device) RefreshFeed, maxAge, visit time.Duration, now func() time.Time) *Refresher {
	return &Refresher{get: get, maxAge: maxAge, visit: visit, now: now, pollEvery: 5 * time.Second}
}

// SetActive tells the refresher whether anyone can see the pictures; while
// it returns false no camera is visited.
func (r *Refresher) SetActive(f func() bool) {
	r.mu.Lock()
	r.active = f
	r.mu.Unlock()
}

// waitActive returns false if ctx ended while paused.
func (r *Refresher) waitActive(ctx context.Context) bool {
	for {
		r.mu.Lock()
		active := r.active
		r.mu.Unlock()
		if active == nil || active() {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(r.pollEvery):
		}
	}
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
			if !r.waitActive(ctx) {
				return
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
	start := time.Now()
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
			// Done at the first picture or when the relay says offline; a
			// temporary failure is retried by the feed within the visit.
			if f.Status().State == Playing {
				return
			}
			if a, at := f.Availability(); a == Offline && !at.Before(start) {
				return // learned during this visit (an old "offline" may be stale)
			}
		}
	}
}
