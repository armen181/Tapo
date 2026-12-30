package video

import (
	"context"
	"errors"
	"image"
	"sync"
	"time"
)

// ClipState is what a clip player is doing.
type ClipState int

const (
	ClipLoading ClipState = iota // FFmpeg started, no picture yet
	ClipPlaying
	ClipPaused
	ClipEnded
	ClipFailed
)

// Clip plays a recorded clip (a cloud event's HLS playlist): FFmpeg reads
// the URL itself at the clip's own speed. Pause stops FFmpeg; Play and
// Seek start it again from the position. At most one FFmpeg runs.
type Clip struct {
	ffmpeg, url string
	dur         time.Duration
	invalidate  func()

	mu     sync.Mutex
	state  ClipState
	err    error
	frame  *image.RGBA
	start  time.Duration // where the current run started
	shown  int           // frames shown since then
	fps    float64
	cancel context.CancelFunc
	done   chan struct{}
}

// NewClip returns a paused player at the start of the clip at url (which
// may carry a token: it is never shown).
func NewClip(ffmpeg, url string, dur time.Duration, invalidate func()) *Clip {
	if invalidate == nil {
		invalidate = func() {}
	}
	return &Clip{ffmpeg: ffmpeg, url: url, dur: dur, invalidate: invalidate, state: ClipPaused, fps: 15}
}

// Play plays from the current position (from the start after the end).
func (c *Clip) Play() {
	c.mu.Lock()
	if c.cancel != nil {
		c.mu.Unlock()
		return
	}
	c.start, c.shown = c.positionLocked(), 0 // after a failure: from where it broke off
	if c.state == ClipEnded {
		c.start = 0
	}
	c.mu.Unlock()
	c.run()
}

// Pause stops playing and keeps the position.
func (c *Clip) Pause() {
	c.stop()
	c.mu.Lock()
	c.start, c.shown = c.positionLocked(), 0
	if c.state == ClipPlaying || c.state == ClipLoading {
		c.state = ClipPaused
	}
	c.mu.Unlock()
	c.invalidate()
}

// Seek moves to t; a playing clip keeps playing from there.
func (c *Clip) Seek(t time.Duration) {
	c.mu.Lock()
	playing := c.cancel != nil
	c.mu.Unlock()
	c.stop()
	c.mu.Lock()
	c.start, c.shown = min(max(t, 0), c.dur), 0
	if !playing && c.state != ClipFailed {
		c.state = ClipPaused
	}
	c.mu.Unlock()
	if playing {
		c.run()
	}
	c.invalidate()
}

// Close stops FFmpeg for good.
func (c *Clip) Close() { c.stop() }

// Frame is the latest picture (nil before the first).
func (c *Clip) Frame() *image.RGBA {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.frame
}

// State reports what the player is doing.
func (c *Clip) State() ClipState {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Err tells why the clip failed (without its URL).
func (c *Clip) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Duration is the clip's length.
func (c *Clip) Duration() time.Duration { return c.dur }

// Position is how far the clip has played.
func (c *Clip) Position() time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.positionLocked()
}

func (c *Clip) positionLocked() time.Duration {
	p := c.start + time.Duration(float64(c.shown)/c.fps*float64(time.Second))
	if c.dur <= 0 { // length unknown: nothing to cap at
		return p
	}
	return min(p, c.dur)
}

func (c *Clip) running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.cancel != nil
}

// run starts FFmpeg from the current position.
func (c *Clip) run() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	c.mu.Lock()
	c.cancel, c.done, c.state, c.err = cancel, done, ClipLoading, nil
	offset := c.start
	c.mu.Unlock()
	c.invalidate()
	go c.play(ctx, done, offset)
}

func (c *Clip) play(ctx context.Context, done chan struct{}, offset time.Duration) {
	defer close(done)
	end := func(state ClipState, err error) {
		c.mu.Lock()
		if c.done == done { // not stopped or replaced meanwhile
			c.state, c.err, c.cancel, c.done = state, err, nil, nil
		}
		c.mu.Unlock()
		c.invalidate()
	}
	dec, err := StartDecoderInput(ctx, c.ffmpeg, c.url, offset)
	if err != nil {
		end(ClipFailed, errors.New("couldn't start FFmpeg"))
		return
	}
	defer dec.Close()
	for fr := range dec.Frames() {
		c.mu.Lock()
		if c.done != done {
			c.mu.Unlock()
			return
		}
		c.frame, c.state = fr.Img, ClipPlaying
		if fr.FPS > 0 {
			c.fps = fr.FPS
		}
		c.shown++
		c.mu.Unlock()
		c.invalidate()
	}
	if ctx.Err() != nil {
		return
	}
	<-dec.Done()
	if err := dec.Err(); err != nil {
		end(ClipFailed, err)
		return
	}
	end(ClipEnded, nil)
}

// stop ends the running FFmpeg and waits for it.
func (c *Clip) stop() {
	c.mu.Lock()
	cancel, done := c.cancel, c.done
	c.cancel, c.done = nil, nil
	c.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}
