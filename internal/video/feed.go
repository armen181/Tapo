package video

import (
	"context"
	"errors"
	"fmt"
	"image"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/hub"
)

// State is what a feed is doing.
type State int

const (
	Connecting State = iota
	Playing
	Failed
	Idle // not streaming (never started, or stopped)
)

// errStopNow cancels a feed that should stop its stream without lingering.
var errStopNow = errors.New("feed: stop now")

// Availability is what is known about whether the camera can stream.
type Availability int

const (
	Unknown Availability = iota
	Online               // it showed a picture
	Offline              // the relay said the camera is offline
)

// Status is a feed's state, with the reason and next retry when failed.
type Status struct {
	State   State
	Err     error
	RetryAt time.Time
}

// FeedConfig wires a feed. Hub and FFmpeg are looked up at every (re)start,
// so a feed keeps working across sign-out/sign-in.
type FeedConfig struct {
	Hub        func() *hub.Hub
	FFmpeg     func() string
	Invalidate func() // asks the window to redraw
	IdleStop   time.Duration
	Backoff    []time.Duration
	ThumbPath  string
	Logf       func(string, ...any)

	thumbs *thumbStore // shared with the camera's other feeds (set by Feeds)
}

// Feed is one camera's live picture, shared by every view that shows it.
type Feed struct {
	cfg FeedConfig

	mu      sync.Mutex
	refs    int
	running bool
	cancel  context.CancelCauseFunc
	runDone chan struct{}
	stopGen int
	frame   *image.RGBA
	fps     float64
	status  Status
	decoder *Decoder
	closed  bool
	retry   chan struct{} // RetryNow: cut a failed run's wait short
}

const (
	thumbEvery = 30 * time.Second
	stallAfter = 2 * time.Second // no frame for this long: show Connecting
)

// NewFeed returns an idle feed.
func NewFeed(cfg FeedConfig) *Feed {
	if cfg.IdleStop <= 0 {
		cfg.IdleStop = 3 * time.Second
	}
	if len(cfg.Backoff) == 0 {
		cfg.Backoff = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 15 * time.Second}
	}
	if cfg.Invalidate == nil {
		cfg.Invalidate = func() {}
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.thumbs == nil {
		cfg.thumbs = newThumbStore(cfg.ThumbPath, cfg.Invalidate)
	}
	return &Feed{cfg: cfg, status: Status{State: Idle}, retry: make(chan struct{}, 1)}
}

// Acquire marks the feed as shown; the first Acquire starts it.
func (f *Feed) Acquire() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return
	}
	f.refs++
	f.stopGen++ // cancels a pending idle stop
	if !f.running {
		f.startLocked()
	}
}

// Release marks one view as gone; after the last one the feed stops once
// IdleStop passes without a new Acquire.
func (f *Feed) Release() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refs == 0 {
		return
	}
	f.refs--
	if f.refs == 0 && f.running {
		f.stopGen++
		g := f.stopGen
		time.AfterFunc(f.cfg.IdleStop, func() { f.idleStop(g) })
	}
}

// ReleaseNow is Release for a view that goes away for good (switching camera
// or quality, a refresher visit): after the last one the stream stops at
// once instead of lingering for IdleStop and the hub's grace period.
func (f *Feed) ReleaseNow() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refs == 0 {
		return
	}
	f.refs--
	if f.refs == 0 && f.running {
		f.stopGen++
		f.stopLocked(errStopNow)
	}
}

// RetryNow starts a failed feed's next session at once instead of after its
// backoff ("Try now"). It does nothing unless the feed is shown and failed.
func (f *Feed) RetryNow() {
	f.mu.Lock()
	ok := f.running && f.status.State == Failed
	f.mu.Unlock()
	if !ok {
		return
	}
	select {
	case f.retry <- struct{}{}:
	default: // one is already waiting
	}
}

// Frame is the newest paced frame (nil before the first).
func (f *Feed) Frame() *image.RGBA {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.frame
}

// Thumbnail is the camera's newest picture (from any quality's feed),
// else the saved one, else nil.
func (f *Feed) Thumbnail() image.Image {
	img, _ := f.cfg.thumbs.get()
	return img
}

// ThumbTime is when Thumbnail was taken (zero when there is none).
func (f *Feed) ThumbTime() time.Time {
	_, at := f.cfg.thumbs.get()
	return at
}

// Availability says whether the camera was seen streaming or offline, and when.
func (f *Feed) Availability() (Availability, time.Time) {
	return f.cfg.thumbs.availability() // shared by the camera's qualities
}

// FrameRate is the decoded stream's frame rate (0 before the first frame).
func (f *Feed) FrameRate() float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.fps
}

// Status reports what the feed is doing.
func (f *Feed) Status() Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

// Close stops the feed now and waits for FFmpeg to exit.
func (f *Feed) Close() {
	f.mu.Lock()
	f.closed = true
	if f.running {
		f.stopLocked(nil)
	}
	done := f.runDone
	f.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (f *Feed) testDecoder() *Decoder {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.decoder
}

func (f *Feed) idleStop(g int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if g != f.stopGen || f.refs > 0 || !f.running {
		return
	}
	f.stopLocked(nil)
}

func (f *Feed) startLocked() {
	ctx, cancel := context.WithCancelCause(context.Background())
	f.cancel, f.running, f.runDone = cancel, true, make(chan struct{})
	f.status = Status{State: Connecting}
	go f.run(ctx, f.runDone)
}

// stopLocked cancels the run; cause errStopNow also skips the hub's grace.
func (f *Feed) stopLocked(cause error) {
	f.cancel(cause)
	f.running = false
}

// setStatusFor sets the status if run (its done channel) is still the
// current run: a stopped run finishing late never overwrites a newer one.
func (f *Feed) setStatusFor(run chan struct{}, s Status) {
	f.mu.Lock()
	cur := f.runDone == run
	if cur {
		f.status = s
	}
	f.mu.Unlock()
	if cur {
		f.cfg.Invalidate()
	}
}

func (f *Feed) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	defer f.saveThumb()
	defer func() {
		// Stopped and no newer run started: say so, so nobody shows "Live".
		f.mu.Lock()
		if f.runDone == done && !f.running {
			f.status = Status{State: Idle}
		}
		f.mu.Unlock()
		f.cfg.Invalidate()
	}()
	failures := 0
	for {
		played, err := f.session(ctx, done)
		if ctx.Err() != nil {
			return
		}
		if played > thumbEvery {
			failures = 0
		}
		if isPermanent(err) {
			f.cfg.thumbs.setAvailability(Offline, time.Now())
		}
		delay := f.cfg.Backoff[min(failures, len(f.cfg.Backoff)-1)]
		failures++
		f.cfg.Logf("feed: %v (retry in %v)", err, delay)
		select { // a Try now left over from an earlier wait doesn't count
		case <-f.retry:
		default:
		}
		f.setStatusFor(done, Status{State: Failed, Err: err, RetryAt: time.Now().Add(delay)})
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		case <-f.retry:
		}
		f.setStatusFor(done, Status{State: Connecting})
	}
}

// session runs one hub subscription + decoder until one of them ends. It
// returns how long it was playing and why it ended.
func (f *Feed) session(ctx context.Context, run chan struct{}) (time.Duration, error) {
	h := f.cfg.Hub()
	if h == nil {
		return 0, errors.New("not signed in")
	}
	v := h.Subscribe()
	defer func() {
		if errors.Is(context.Cause(ctx), errStopNow) {
			v.CloseNow()
		} else {
			v.Close()
		}
	}()
	// Start FFmpeg only once the camera sends video: an offline camera
	// would otherwise spawn and kill a process on every retry.
	var first []byte
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case chunk, ok := <-v.C:
		if !ok {
			if err := v.Err(); err != nil {
				return 0, err
			}
			return 0, errors.New("the camera stream ended")
		}
		first = chunk
	}
	dec, err := StartDecoder(ctx, f.cfg.FFmpeg(), h.Format())
	if err != nil {
		return 0, err
	}
	defer dec.Close()
	f.mu.Lock()
	f.decoder = dec
	f.mu.Unlock()

	hubEnded := make(chan struct{})
	var writeErr error // why the writer stopped; set before hubEnded closes
	go func() {
		defer close(hubEnded)
		if writeErr = dec.Write(first); writeErr != nil {
			return
		}
		for chunk := range v.C {
			if writeErr = dec.Write(chunk); writeErr != nil {
				return
			}
		}
	}()

	var p pacer
	fps := 15.0
	ticker := time.NewTicker(time.Duration(float64(time.Second) / fps))
	defer ticker.Stop()
	var playStart, lastThumb, lastShown time.Time
	played := func() time.Duration {
		if playStart.IsZero() {
			return 0
		}
		return time.Since(playStart)
	}
	frames := dec.Frames()
	for {
		select {
		case <-ctx.Done():
			return played(), ctx.Err()
		case <-hubEnded:
			if writeErr != nil { // FFmpeg stopped reading: it is the decoder that ended
				select {
				case <-dec.Done():
				case <-ctx.Done():
					return played(), ctx.Err()
				}
				if err := dec.Err(); err != nil {
					return played(), fmt.Errorf("video decoder stopped: %w", err)
				}
				return played(), fmt.Errorf("video decoder stopped: %w", writeErr)
			}
			if err := v.Err(); err != nil {
				return played(), err // e.g. the hub gave up: camera offline
			}
			return played(), errors.New("the camera stream ended")
		case fr, ok := <-frames:
			if !ok {
				if err := dec.Err(); err != nil {
					return played(), fmt.Errorf("video decoder stopped: %w", err)
				}
				return played(), errors.New("video decoder stopped")
			}
			if fr.FPS > 0 && fr.FPS != fps {
				fps = fr.FPS
				ticker.Reset(time.Duration(float64(time.Second) / fps))
			}
			p.push(fr)
		case <-ticker.C:
			fr, ok := p.tick()
			if !ok {
				// No new picture: after a short gap stop pretending to be
				// live; the UI dims the last frame and says "Connecting…".
				gap := max(stallAfter, 3*time.Duration(float64(time.Second)/fps))
				if !lastShown.IsZero() && time.Since(lastShown) > gap && f.Status().State == Playing {
					f.setStatusFor(run, Status{State: Connecting})
				}
				continue
			}
			lastShown = time.Now()
			f.mu.Lock()
			if f.runDone != run { // stopped and restarted: the new run owns the picture
				f.mu.Unlock()
				continue
			}
			f.frame, f.fps = fr.Img, fps
			first := f.status.State != Playing
			f.status = Status{State: Playing}
			f.mu.Unlock()
			f.cfg.thumbs.setAvailability(Online, lastShown)
			f.cfg.thumbs.set(fr.Img, lastShown)
			if first {
				playStart = time.Now()
			}
			if time.Since(lastThumb) > thumbEvery {
				lastThumb = time.Now()
				go f.saveThumb()
			}
			f.cfg.Invalidate()
		}
	}
}

// saveThumb writes the camera's newest picture to disk.
func (f *Feed) saveThumb() { f.cfg.thumbs.save() }

// isPermanent reports an error that says retrying won't help (camera offline).
func isPermanent(err error) bool {
	var p interface{ Permanent() bool }
	return errors.As(err, &p) && p.Permanent()
}

// scaleDown box-filters src to at most maxW pixels wide.
func scaleDown(src *image.RGBA, maxW int) *image.RGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if sw <= maxW {
		return src
	}
	dw, dh := maxW, max(1, sh*maxW/sw)
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		y0, y1 := y*sh/dh, max((y+1)*sh/dh, y*sh/dh+1)
		for x := 0; x < dw; x++ {
			x0, x1 := x*sw/dw, max((x+1)*sw/dw, x*sw/dw+1)
			var r, g, b, n int
			for yy := y0; yy < y1; yy++ {
				row := src.Pix[yy*src.Stride:]
				for xx := x0; xx < x1; xx++ {
					r += int(row[xx*4])
					g += int(row[xx*4+1])
					b += int(row[xx*4+2])
					n++
				}
			}
			o := y*dst.Stride + x*4
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = uint8(r/n), uint8(g/n), uint8(b/n), 255
		}
	}
	return dst
}
