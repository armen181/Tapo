package audio

import (
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

type slowOut struct {
	fakeOut
	gate chan struct{}
}

func (o *slowOut) Play(s *Stream) error { <-o.gate; return o.fakeOut.Play(s) }

// Stop issued while Start is still opening the device (as the GUI does from
// two unordered u.run goroutines) leaves the listener playing.
func TestReview_StopDuringStart(t *testing.T) {
	h := audioHub(t)
	out := &slowOut{gate: make(chan struct{})}
	l := NewListener(func(tapo.Device, relay.Quality) *hub.Hub { return h }, out)
	done := make(chan error)
	go func() { done <- l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD) }()
	time.Sleep(50 * time.Millisecond)
	l.Stop() // user switched camera: UI already shows "not listening"
	close(out.gate)
	<-done
	time.Sleep(200 * time.Millisecond)
	t.Logf("after Stop: Active=%v hubRunning=%v", l.Active(), h.Running())
	if l.Active() || h.Running() {
		t.Errorf("listening outlived Stop: Active=%v hub running=%v", l.Active(), h.Running())
	}
}

// Two overlapping Starts leak one audio subscription: the hub never stops.
func TestReview_OverlappingStarts(t *testing.T) {
	h := audioHub(t)
	out := &slowOut{gate: make(chan struct{})}
	l := NewListener(func(tapo.Device, relay.Quality) *hub.Hub { return h }, out)
	done := make(chan error, 2)
	go func() { done <- l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD) }()
	go func() { done <- l.Start(tapo.Device{DeviceID: "D1"}, relay.QualityHD) }()
	time.Sleep(50 * time.Millisecond)
	close(out.gate)
	<-done
	<-done
	l.Stop()
	time.Sleep(200 * time.Millisecond)
	if h.Running() {
		t.Errorf("hub still running after Stop: a subscription leaked")
	}
}
