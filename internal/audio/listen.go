package audio

import (
	"errors"
	"sync"

	"tapo-go/internal/hub"
	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

// Out plays a stream (*Player).
type Out interface {
	Play(s *Stream) error
	Stop()
	SetVolume(v float64)
}

// Listener plays one camera's audio at a time: it listens on the camera's
// hub (which keeps the stream running) and feeds the decoded audio to out.
type Listener struct {
	hubAt func(tapo.Device, relay.Quality) *hub.Hub
	out   Out

	mu  sync.Mutex
	sub *hub.AudioViewer
}

// NewListener returns a silent listener.
func NewListener(hubAt func(tapo.Device, relay.Quality) *hub.Hub, out Out) *Listener {
	return &Listener{hubAt: hubAt, out: out}
}

// Start plays d's audio from its stream at quality q, replacing any other.
func (l *Listener) Start(d tapo.Device, q relay.Quality) error {
	l.Stop()
	h := l.hubAt(d, q)
	if h == nil {
		return errors.New("audio: not signed in")
	}
	a := h.SubscribeAudio()
	s := NewStream()
	if err := l.out.Play(s); err != nil {
		a.Close()
		return err
	}
	go func() {
		for c := range a.C {
			s.Push(c)
		}
	}()
	l.mu.Lock()
	l.sub = a
	l.mu.Unlock()
	return nil
}

// Stop silences the listener and lets the camera's stream go.
func (l *Listener) Stop() {
	l.mu.Lock()
	sub := l.sub
	l.sub = nil
	l.mu.Unlock()
	if sub != nil {
		sub.Close()
		l.out.Stop()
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
