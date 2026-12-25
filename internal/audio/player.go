package audio

import (
	"sync"
	"time"

	"github.com/ebitengine/oto/v3"
)

var (
	ctxOnce sync.Once
	ctx     *oto.Context
	ctxErr  error
)

// context opens the sound device once per process (16 kHz mono s16le).
func context() (*oto.Context, error) {
	ctxOnce.Do(func() {
		c, ready, err := oto.NewContext(&oto.NewContextOptions{
			SampleRate:   Rate,
			ChannelCount: 1,
			Format:       oto.FormatSignedInt16LE,
			BufferSize:   100 * time.Millisecond,
		})
		if err != nil {
			ctxErr = err
			return
		}
		<-ready
		ctx = c
	})
	return ctx, ctxErr
}

// Player plays one stream at a time.
type Player struct {
	mu     sync.Mutex
	cur    *oto.Player
	volume float64
}

// NewPlayer returns a stopped player at full volume; the sound device is
// opened on the first Play.
func NewPlayer() *Player { return &Player{volume: 1} }

// Play starts s, replacing what was playing.
func (p *Player) Play(s *Stream) error {
	c, err := context()
	if err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cur != nil {
		_ = p.cur.Close()
	}
	p.cur = c.NewPlayer(s)
	p.cur.SetBufferSize(Rate / 10 * 2) // 100 ms of 16-bit samples
	p.cur.SetVolume(p.volume)
	p.cur.Play()
	return nil
}

// Stop ends playback.
func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cur != nil {
		_ = p.cur.Close()
		p.cur = nil
	}
}

// SetVolume sets the volume from 0 to 1.
func (p *Player) SetVolume(v float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = min(max(v, 0), 1)
	if p.cur != nil {
		p.cur.SetVolume(p.volume)
	}
}

// Playing reports whether a stream is playing.
func (p *Player) Playing() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cur != nil
}
