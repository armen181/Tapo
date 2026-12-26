// Package hub runs one camera's live stream for any number of viewers:
// it starts the relay when the first viewer arrives, re-negotiates on every
// relay rotation without the viewers noticing, and stops shortly after the
// last viewer leaves.
package hub

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/media"
	"github.com/armen181/Tapo/internal/relay"
)

// Upstream is one relay pull session (*relay.Session satisfies it).
type Upstream interface {
	Done() <-chan struct{}
	Err() error
	Close() error
}

// Config wires a hub to the relay. Zero values take the defaults.
type Config struct {
	Name      string
	Negotiate func(ctx context.Context) (*relay.StreamInfo, error)
	Dial      func(ctx context.Context, info *relay.StreamInfo, onVideo func(b []byte, ts bool)) (Upstream, error)

	Grace        time.Duration   // keep streaming this long after the last viewer leaves (10 s)
	Backoff      []time.Duration // waits after consecutive failures; last repeats (1, 2, 4, 8 s)
	MaxFailures  int             // give up after this many consecutive failures (6)
	ViewerBuffer int             // chunks buffered per viewer (1024)
	MaxGOPBytes  int             // cap on the cached keyframe group for late joiners (8 MiB)
	Logf         func(format string, args ...any)
}

// Format is the kind of bytes the camera sends.
type Format int

const (
	FormatUnknown Format = iota
	FormatTS             // MPEG-TS
	FormatH264           // raw H.264 Annex-B
)

func (f Format) String() string {
	switch f {
	case FormatTS:
		return "ts"
	case FormatH264:
		return "h264"
	}
	return "unknown"
}

// ErrClosed is the viewer error after Hub.Close.
var ErrClosed = errors.New("hub: closed")

// Hub is one camera's stream.
type Hub struct {
	cfg Config

	mu        sync.Mutex
	viewers   map[*Viewer]struct{}
	running   bool
	cancel    context.CancelFunc
	runDone   chan struct{}
	graceGen  int
	gen       int // current relay session; stale callbacks are ignored
	filter    *media.TSFilter
	annexb    media.AnnexBSync
	format    Format
	gop       [][]byte
	gopBytes  int
	gopValid  bool
	sessBytes int
	sessTS    bool // this relay session has sent MPEG-TS
	closed    bool // Close was called: never start again

	audioViewers map[*AudioViewer]struct{}
	audio        media.AudioExtractor // runs only while someone listens
}

// AudioViewer receives the camera's G.711 audio. Chunks are dropped when
// it falls behind.
type AudioViewer struct {
	C      <-chan media.AudioChunk
	c      chan media.AudioChunk
	h      *Hub
	closed bool
}

// SubscribeAudio adds a listener; like a viewer it starts the stream and
// keeps it running.
func (h *Hub) SubscribeAudio() *AudioViewer {
	h.mu.Lock()
	defer h.mu.Unlock()
	a := &AudioViewer{c: make(chan media.AudioChunk, 64), h: h}
	a.C = a.c
	if h.closed {
		a.closed = true
		close(a.c)
		return a
	}
	h.graceGen++
	if h.audioViewers == nil {
		h.audioViewers = map[*AudioViewer]struct{}{}
	}
	if len(h.audioViewers) == 0 {
		h.audio.Reset() // no stale half-packets from an earlier listener
	}
	h.audioViewers[a] = struct{}{}
	if !h.running {
		h.startLocked()
	}
	return a
}

// Close removes the listener; after the last viewer or listener the
// stream stops once the grace period passes.
func (a *AudioViewer) Close() {
	h := a.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if a.closed {
		return
	}
	h.endAudioLocked(a)
	if h.watchers() == 0 && h.running {
		h.graceGen++
		g := h.graceGen
		time.AfterFunc(h.cfg.Grace, func() { h.graceExpired(g) })
	}
}

// CloseNow removes the listener; if nobody else watches, the stream stops
// at once (no grace).
func (a *AudioViewer) CloseNow() {
	h := a.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if a.closed {
		return
	}
	h.endAudioLocked(a)
	if h.watchers() == 0 && h.running {
		h.graceGen++
		h.stopLocked()
	}
}

func (h *Hub) endAudioLocked(a *AudioViewer) {
	if a.closed {
		return
	}
	a.closed = true
	delete(h.audioViewers, a)
	close(a.c)
}

// watchers counts video viewers and audio listeners.
func (h *Hub) watchers() int { return len(h.viewers) + len(h.audioViewers) }

// Viewer receives the stream. Chunks on C must not be modified.
type Viewer struct {
	C <-chan []byte

	c       chan []byte
	h       *Hub
	waitKey bool
	closed  bool
	err     error
}

// New returns an idle hub.
func New(cfg Config) *Hub {
	if cfg.Grace <= 0 {
		cfg.Grace = 10 * time.Second
	}
	if len(cfg.Backoff) == 0 {
		cfg.Backoff = []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	}
	if cfg.MaxFailures <= 0 {
		cfg.MaxFailures = 6
	}
	if cfg.ViewerBuffer <= 0 {
		cfg.ViewerBuffer = 1024
	}
	if cfg.MaxGOPBytes <= 0 {
		cfg.MaxGOPBytes = 8 << 20
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	return &Hub{cfg: cfg, viewers: map[*Viewer]struct{}{}, filter: media.NewTSFilter()}
}

// Subscribe adds a viewer, starting the stream if it is idle. A viewer
// joining a running stream first gets the current keyframe group.
func (h *Hub) Subscribe() *Viewer {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.graceGen++ // cancel a pending grace stop
	v := &Viewer{c: make(chan []byte, h.cfg.ViewerBuffer), h: h}
	v.C = v.c
	if h.closed {
		v.closed, v.err = true, ErrClosed
		close(v.c)
		return v
	}
	if h.gopValid && len(h.gop) > 0 && len(h.gop) <= cap(v.c) {
		for _, b := range h.gop {
			v.c <- b
		}
	} else {
		v.waitKey = true
	}
	h.viewers[v] = struct{}{}
	if !h.running {
		h.startLocked()
	}
	return v
}

// Format is the format of the latest video bytes.
func (h *Hub) Format() Format {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.format
}

// Running reports whether the hub is negotiating or streaming.
func (h *Hub) Running() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running
}

// Close stops the stream now and ends every viewer. It returns after the
// relay session has been closed (stop-preview sent).
func (h *Hub) Close() {
	h.mu.Lock()
	h.closed = true
	for v := range h.viewers {
		h.endViewerLocked(v, ErrClosed)
	}
	for a := range h.audioViewers {
		h.endAudioLocked(a)
	}
	if h.running {
		h.stopLocked()
	}
	done := h.runDone
	h.mu.Unlock()
	if done != nil {
		<-done
	}
}

// Close removes the viewer; after the last one the stream stops once the
// grace period passes without a new viewer.
func (v *Viewer) Close() {
	h := v.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if v.closed {
		return
	}
	h.endViewerLocked(v, nil)
	if h.watchers() == 0 && h.running {
		h.graceGen++
		g := h.graceGen
		time.AfterFunc(h.cfg.Grace, func() { h.graceExpired(g) })
	}
}

// CloseNow removes the viewer; if it was the last one the stream stops at
// once, without the grace period (the viewer won't come back soon).
func (v *Viewer) CloseNow() {
	h := v.h
	h.mu.Lock()
	defer h.mu.Unlock()
	if v.closed {
		return
	}
	h.endViewerLocked(v, nil)
	if h.watchers() == 0 && h.running {
		h.graceGen++
		h.cfg.Logf("%s: last viewer left, stopping stream", h.cfg.Name)
		h.stopLocked()
	}
}

// Err tells why the hub ended this viewer (nil if the viewer closed itself).
func (v *Viewer) Err() error {
	v.h.mu.Lock()
	defer v.h.mu.Unlock()
	return v.err
}

func (h *Hub) endViewerLocked(v *Viewer, err error) {
	if v.closed {
		return
	}
	v.closed = true
	v.err = err
	delete(h.viewers, v)
	close(v.c)
}

func (h *Hub) graceExpired(g int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if g != h.graceGen || h.watchers() > 0 || !h.running {
		return
	}
	h.cfg.Logf("%s: no viewers, stopping stream", h.cfg.Name)
	h.stopLocked()
}

func (h *Hub) startLocked() {
	ctx, cancel := context.WithCancel(context.Background())
	h.cancel = cancel
	h.running = true
	h.runDone = make(chan struct{})
	h.resetGOPLocked()
	go h.run(ctx, h.runDone)
}

func (h *Hub) stopLocked() {
	h.cancel()
	h.running = false
	h.gen++
	h.resetGOPLocked()
}

func (h *Hub) resetGOPLocked() {
	h.gop, h.gopBytes, h.gopValid = nil, 0, false
}

func (h *Hub) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	failures := 0
	for {
		err := h.session(ctx)
		if ctx.Err() != nil {
			return
		}
		if err == nil { // the relay rotated after delivering video
			failures = 0
			continue
		}
		failures++
		h.cfg.Logf("%s: attempt %d failed: %v", h.cfg.Name, failures, err)
		if isPermanent(err) {
			h.giveUp(ctx, err) // e.g. camera offline: retrying won't help
			return
		}
		if failures >= h.cfg.MaxFailures {
			h.giveUp(ctx, fmt.Errorf("gave up after %d attempts: %w", failures, err))
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(h.cfg.Backoff[min(failures-1, len(h.cfg.Backoff)-1)]):
		}
	}
}

// session runs one negotiate + relay pull. nil means it delivered video and
// ended normally (rotation); an error counts as a failure.
func (h *Hub) session(ctx context.Context) error {
	info, err := h.cfg.Negotiate(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	h.mu.Lock()
	h.gen++
	gen := h.gen
	h.filter.ResetCarry()
	h.annexb.Reset()
	h.audio.Reset()
	h.sessBytes = 0
	h.sessTS = false
	h.mu.Unlock()
	up, err := h.cfg.Dial(ctx, info, func(b []byte, ts bool) { h.onVideo(gen, b, ts) })
	if ctx.Err() != nil {
		if up != nil {
			up.Close()
		}
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	h.cfg.Logf("%s: relay session started", h.cfg.Name)
	select {
	case <-up.Done():
	case <-ctx.Done():
		up.Close()
		return ctx.Err()
	}
	h.mu.Lock()
	got := h.sessBytes
	h.mu.Unlock()
	if got == 0 {
		if err := up.Err(); isPermanent(err) {
			return err
		}
		return fmt.Errorf("relay session ended without video: %w", up.Err())
	}
	h.cfg.Logf("%s: relay session ended (%v), renegotiating", h.cfg.Name, up.Err())
	return nil
}

// isPermanent reports an error that says retrying won't help.
func isPermanent(err error) bool {
	var p interface{ Permanent() bool }
	return errors.As(err, &p) && p.Permanent()
}

func (h *Hub) giveUp(ctx context.Context, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if ctx.Err() != nil {
		return // stopped meanwhile; stop already cleaned up
	}
	for v := range h.viewers {
		h.endViewerLocked(v, err)
	}
	for a := range h.audioViewers {
		h.endAudioLocked(a)
	}
	h.stopLocked()
}

func (h *Hub) onVideo(gen int, b []byte, ts bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if gen != h.gen || !h.running {
		return
	}
	if ts {
		h.sessTS = true
	} else if h.sessTS {
		ts = true // never feed the raw path in a TS session
	}
	if ts && len(h.audioViewers) > 0 {
		for _, c := range h.audio.Write(b) {
			for a := range h.audioViewers {
				select {
				case a.c <- c:
				default: // a slow listener loses audio, never the stream
				}
			}
		}
	}
	var out []byte
	if ts {
		out = h.filter.Write(b)
		h.format = FormatTS
	} else {
		out = h.annexb.Write(b)
		h.format = FormatH264
	}
	if len(out) == 0 {
		return
	}
	h.sessBytes += len(out)
	var key bool
	if ts {
		key = h.filter.Keyframe(out) // looks inside the video packets only
	} else {
		key = media.ContainsSPS(out)
	}
	switch {
	case key:
		h.gop, h.gopBytes, h.gopValid = [][]byte{out}, len(out), true
	case h.gopValid && h.gopBytes+len(out) <= h.cfg.MaxGOPBytes:
		h.gop = append(h.gop, out)
		h.gopBytes += len(out)
	default:
		h.resetGOPLocked() // too big: late joiners wait for the next keyframe
	}
	for v := range h.viewers {
		if v.waitKey {
			if !key {
				continue
			}
			v.waitKey = false
		}
		select {
		case v.c <- out:
		default:
			v.waitKey = true // lagging: skip ahead to the next keyframe
		}
	}
}
