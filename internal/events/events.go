// Package events lists the cameras' cloud events, caches their snapshots
// and polls for new ones (desktop alerts).
package events

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // snapshots are JPEG
	"sort"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// Cloud is the event part of *tapo.Client.
type Cloud interface {
	EventsURL(ctx context.Context, s *tapo.Session) (string, error)
	Events(ctx context.Context, s *tapo.Session, base string, deviceIDs []string, start, end time.Time, pageSize int, from string) (tapo.EventPage, error)
	Snapshot(ctx context.Context, m tapo.Media) ([]byte, error)
}

// Keeper hands out and renews the session (*store.Keeper).
type Keeper interface {
	Session() *tapo.Session
	Renew(ctx context.Context, used *tapo.Session) (*tapo.Session, error)
}

const (
	window    = 7 * 24 * time.Hour // how far back events are listed
	cacheSize = 200                // decoded snapshots kept
	pageSize  = 50
)

// Service lists events of one signed-in account.
type Service struct {
	c   Cloud
	k   Keeper
	now func() time.Time

	mu    sync.Mutex
	base  string
	cache map[string]*list.Element
	order *list.List // most recent first
}

type cached struct {
	key string
	img image.Image
}

// New returns the event service of the account behind k.
func New(c Cloud, k Keeper, now func() time.Time) *Service {
	return &Service{c: c, k: k, now: now, cache: map[string]*list.Element{}, order: list.New()}
}

// List returns up to n newest events before `before` (zero: now) within
// the last 7 days, and the `before` for the next page. A page never ends
// in the middle of events sharing one timestamp.
func (s *Service) List(ctx context.Context, cameras []string, before time.Time, n int) ([]tapo.Event, time.Time, error) {
	end := s.now()
	if !before.IsZero() {
		end = before.Add(-time.Millisecond)
	}
	evs, err := s.fetch(ctx, cameras, s.now().Add(-window), end, n+pageSize)
	if err != nil {
		return nil, time.Time{}, err
	}
	if len(evs) > n {
		cut := n
		for cut < len(evs) && evs[cut].Time.Equal(evs[n-1].Time) {
			cut++
		}
		evs = evs[:cut]
	}
	if len(evs) == 0 {
		return nil, time.Time{}, nil
	}
	return evs, evs[len(evs)-1].Time, nil
}

// fetch collects up to max events between start and end, newest first,
// following page cursors, without repeats.
func (s *Service) fetch(ctx context.Context, cameras []string, start, end time.Time, max int) ([]tapo.Event, error) {
	var out []tapo.Event
	err := s.withSession(ctx, func(sess *tapo.Session) error {
		out = out[:0]
		base, err := s.baseURL(ctx, sess)
		if err != nil {
			return err
		}
		seen := map[string]bool{}
		from := ""
		for len(out) < max {
			page, err := s.c.Events(ctx, sess, base, cameras, start, end, min(pageSize, max-len(out)), from)
			if err != nil {
				return err
			}
			added := 0
			for _, e := range page.Events {
				if !seen[e.ID] {
					seen[e.ID] = true
					out = append(out, e)
					added++
				}
			}
			// Stop at the end, and if the cursor stops moving or a page
			// brings nothing new (a server bug would otherwise loop forever).
			if page.Next == "" || page.Next == from || added == 0 {
				break
			}
			from = page.Next
		}
		return nil
	})
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, err
}

func (s *Service) baseURL(ctx context.Context, sess *tapo.Session) (string, error) {
	s.mu.Lock()
	base := s.base
	s.mu.Unlock()
	if base != "" {
		return base, nil
	}
	base, err := s.c.EventsURL(ctx, sess)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.base = base
	s.mu.Unlock()
	return base, nil
}

// withSession runs f, renewing an expired session once.
func (s *Service) withSession(ctx context.Context, f func(*tapo.Session) error) error {
	for attempt := 0; ; attempt++ {
		sess := s.k.Session()
		err := f(sess)
		var apiErr *tapo.APIError
		if attempt == 0 && errors.As(err, &apiErr) && tapo.IsAuthError(apiErr.Code) {
			if _, rerr := s.k.Renew(ctx, sess); rerr != nil {
				return fmt.Errorf("%w; renewing the session failed: %v", err, rerr)
			}
			continue
		}
		return err
	}
}

// Snapshot downloads, decrypts and decodes an event's picture (cached).
func (s *Service) Snapshot(ctx context.Context, e tapo.Event) (image.Image, error) {
	key := e.ID
	if key == "" {
		key = e.Snapshot.URL
	}
	s.mu.Lock()
	if el, ok := s.cache[key]; ok {
		s.order.MoveToFront(el)
		img := el.Value.(*cached).img
		s.mu.Unlock()
		return img, nil
	}
	s.mu.Unlock()
	data, err := s.c.Snapshot(ctx, e.Snapshot)
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("events: snapshot: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.cache[key]; !ok {
		s.cache[key] = s.order.PushFront(&cached{key: key, img: img})
		for s.order.Len() > cacheSize {
			old := s.order.Back()
			s.order.Remove(old)
			delete(s.cache, old.Value.(*cached).key)
		}
	}
	return img, nil
}

// Poller asks for new events now and then and reports each once.
type Poller struct {
	s     *Service
	every time.Duration
	onNew func([]tapo.Event)

	mu     sync.Mutex
	cancel context.CancelFunc
	done   chan struct{}

	baseline bool
	mark     time.Time            // the newest event time seen (server clock)
	seen     map[string]time.Time // events already seen, by ID → event time
}

const (
	// lookback is how far before the newest seen event each poll looks
	// again: an event can appear after a newer one (cameras upload at
	// different speeds), and it must still alert.
	lookback = 5 * time.Minute
	// pollTimeout bounds one poll, so a hung request can't stop polling.
	pollTimeout = 30 * time.Second
	// pollMax caps the events one poll reads.
	pollMax = 200
)

// Poller returns a stopped poller calling onNew (oldest first) with events
// that appear after its first poll.
func (s *Service) Poller(every time.Duration, onNew func([]tapo.Event)) *Poller {
	return &Poller{s: s, every: every, onNew: onNew}
}

// Start begins polling (the first poll only notes what already exists).
func (p *Poller) Start() {
	p.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	p.mu.Lock()
	p.cancel, p.done = cancel, done
	p.mu.Unlock()
	go p.run(ctx, done)
}

// Stop ends polling and waits for it.
func (p *Poller) Stop() {
	p.mu.Lock()
	cancel, done := p.cancel, p.done
	p.cancel, p.done = nil, nil
	p.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (p *Poller) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	tick := time.NewTicker(p.every)
	defer tick.Stop()
	for {
		p.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func (p *Poller) poll(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, pollTimeout)
	defer cancel()
	if !p.baseline {
		// The first poll alerts nothing: it notes the newest event (in the
		// server's clock) and every event in the lookback window before it.
		evs, _, err := p.s.List(ctx, nil, time.Time{}, 1)
		if err != nil {
			return // try again next time; never alert on old events
		}
		mark := p.s.now()
		if len(evs) > 0 {
			mark = evs[0].Time
		}
		recent, err := p.s.fetch(ctx, nil, mark.Add(-lookback), p.s.now(), pollMax)
		if err != nil || ctx.Err() != nil {
			return
		}
		p.mark, p.seen = mark, map[string]time.Time{}
		for _, e := range append(evs, recent...) {
			p.note(e)
		}
		p.baseline = true
		return
	}
	evs, err := p.s.fetch(ctx, nil, p.mark.Add(-lookback), p.s.now(), pollMax)
	if err != nil || ctx.Err() != nil {
		return
	}
	var fresh []tapo.Event
	for _, e := range evs {
		if _, ok := p.seen[e.ID]; !ok {
			fresh = append(fresh, e)
		}
		p.note(e)
	}
	for id, t := range p.seen { // forget what no poll can return again
		if t.Before(p.mark.Add(-2 * lookback)) {
			delete(p.seen, id)
		}
	}
	if len(fresh) == 0 {
		return
	}
	sort.SliceStable(fresh, func(i, j int) bool { return fresh[i].Time.Before(fresh[j].Time) })
	p.onNew(fresh)
}

func (p *Poller) note(e tapo.Event) {
	p.seen[e.ID] = e.Time
	if e.Time.After(p.mark) {
		p.mark = e.Time
	}
}
