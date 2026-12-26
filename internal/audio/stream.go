package audio

import (
	"io"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/media"
)

// Rate is the playback rate: 16 kHz mono, 16-bit little endian.
const Rate = 16000

const (
	maxBuffered = Rate / 2      // 500 ms: older audio is dropped
	prime       = Rate * 2 / 10 // 200 ms gathered after running dry
)

// Stream buffers decoded audio between the network and the sound card.
type Stream struct {
	mu      sync.Mutex
	buf     []int16
	playing bool // false: gathering after an underrun
	closed  bool
}

// NewStream returns an empty stream.
func NewStream() *Stream { return &Stream{} }

// Push decodes a chunk and queues it, keeping at most 500 ms (the newest).
func (s *Stream) Push(c media.AudioChunk) {
	pcm := DecodeG711(c.Codec, c.Data)
	if c.Rate == 8000 {
		pcm = Upsample2(pcm)
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.buf = append(s.buf, pcm...)
	if over := len(s.buf) - maxBuffered; over > 0 {
		s.buf = append(s.buf[:0], s.buf[over:]...)
	}
	s.mu.Unlock()
}

// Buffered is how much audio is queued.
func (s *Stream) Buffered() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(len(s.buf)) * time.Second / Rate
}

// Read fills p with s16le samples, or silence while there isn't enough
// queued; it never blocks (the sound card reads continuously).
func (s *Stream) Read(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return 0, io.EOF
	}
	n := len(p) / 2
	if !s.playing && len(s.buf) >= prime {
		s.playing = true
	}
	i := 0
	if s.playing {
		for ; i < n && i < len(s.buf); i++ {
			v := uint16(s.buf[i])
			p[2*i], p[2*i+1] = byte(v), byte(v>>8)
		}
		s.buf = append(s.buf[:0], s.buf[i:]...)
		if len(s.buf) == 0 {
			s.playing = false // ran dry: gather again before playing
		}
	}
	for ; i < n; i++ {
		p[2*i], p[2*i+1] = 0, 0
	}
	return 2 * n, nil
}

// Close ends the stream: Read returns io.EOF, so the sound card drops it
// at once instead of playing what is still queued.
func (s *Stream) Close() {
	s.mu.Lock()
	s.closed, s.buf = true, nil
	s.mu.Unlock()
}
