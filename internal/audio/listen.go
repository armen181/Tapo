package audio

import (
	"errors"
	"sync"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

// Out plays a stream (*Player).
type Out interface {
	Play(s *Stream) error
	Stop()
	SetVolume(v float64)
}

// Listener plays one camera's audio at a time: it listens on the camera's
// hub (which keeps the stream running) and feeds the decoded audio to out.
// Starts run one after another; Stop never waits for a slow Start (opening
// the sound device): it marks it stale and the Start undoes itself.
type Listener struct {
	hubAt func(tapo.Device, relay.Quality) *hub.Hub
	out   Out

	starts sync.Mutex // one Start at a time
	mu     sync.Mutex // guards the fields below
	stops  int        // bumped by Stop
	sub    *hub.AudioViewer
	stream *Stream
}

// NewListener returns a silent listener.
func NewListener(hubAt func(tapo.Device, relay.Quality) *hub.Hub, out Out) *Listener {
	return &Listener{hubAt: hubAt, out: out}
}

// Start plays d's audio from its stream at quality q, replacing any other.
func (l *Listener) Start(d tapo.Device, q relay.Quality) error {
	l.starts.Lock()
	defer l.starts.Unlock()
	l.mu.Lock()
	stops := l.stops
	old, oldS := l.sub, l.stream
	l.sub, l.stream = nil, nil
	l.mu.Unlock()
	release(old, oldS)
	h := l.hubAt(d, q)
	if h == nil {
		return errors.New("audio: not signed in")
	}
	a := h.SubscribeAudio()
	s := NewStream()
	if err := l.out.Play(s); err != nil {
		a.CloseNow()
		return err
	}
	l.mu.Lock()
	if l.stops != stops { // stopped while the device was opening
		l.mu.Unlock()
		release(a, s)
		l.out.Stop()
		return nil
	}
	l.sub, l.stream = a, s
	l.mu.Unlock()
	go func() {
		for c := range a.C {
			s.Push(c)
		}
		// The listener left, or the stream ended (camera offline): either
		// way this camera is no longer being listened to.
		s.Close()
		l.mu.Lock()
		if l.sub == a {
			l.sub, l.stream = nil, nil
		}
		l.mu.Unlock()
	}()
	return nil
}

// Stop silences the listener and lets the camera's stream stop at once.
func (l *Listener) Stop() {
	l.mu.Lock()
	l.stops++
	sub, s := l.sub, l.stream
	l.sub, l.stream = nil, nil
	l.mu.Unlock()
	release(sub, s)
	l.out.Stop()
}

// release ends a listening: no grace for the stream (the next camera's
// stream shouldn't compete with it), and the queued sound is dropped.
func release(a *hub.AudioViewer, s *Stream) {
	if a != nil {
		a.CloseNow()
	}
	if s != nil {
		s.Close()
	}
}

// SetVolume sets the volume from 0 to 1.
func (l *Listener) SetVolume(v float64) { l.out.SetVolume(v) }

// Active reports whether a camera is being listened to.
func (l *Listener) Active() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sub != nil
}
