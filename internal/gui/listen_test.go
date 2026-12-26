package gui

import (
	"slices"
	"sync"
	"testing"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

type fakeListen struct {
	mu     sync.Mutex
	calls  []string
	volume float64
}

func (l *fakeListen) Start(d tapo.Device, q relay.Quality) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, "start "+d.DeviceID+" "+string(q))
	return nil
}
func (l *fakeListen) Stop() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.calls = append(l.calls, "stop")
}
func (l *fakeListen) SetVolume(v float64) { l.mu.Lock(); l.volume = v; l.mu.Unlock() }
func (l *fakeListen) Active() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.calls) > 0 && l.calls[len(l.calls)-1] != "stop"
}
func (l *fakeListen) log() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.calls...)
}

func listenUI(t *testing.T) (*UI, *fakeAccount, *fakeListen) {
	t.Helper()
	u, a, _ := signedInUI(t, 4)
	l := &fakeListen{}
	u.d.Listen = l
	u.OpenCamera(a.cams[0].DeviceID)
	return u, a, l
}

func TestListen_StartStop(t *testing.T) {
	u, a, l := listenUI(t)
	u.toggleListen()
	u.Drain()
	u.toggleListen()
	u.Drain()
	if got := l.log(); !slices.Equal(got, []string{"start " + a.cams[0].DeviceID + " HD", "stop"}) {
		t.Fatalf("calls %v", got)
	}
}

func TestListen_StopsOnSwitchAndLeave(t *testing.T) {
	for name, act := range map[string]func(u *UI, a *fakeAccount){
		"switch":  func(u *UI, a *fakeAccount) { u.switchCamera(a.cams[1].DeviceID) },
		"quality": func(u *UI, a *fakeAccount) { u.toggleQuality() },
		"back":    func(u *UI, a *fakeAccount) { u.Back() },
		"signout": func(u *UI, a *fakeAccount) { u.SignOut() },
	} {
		u, a, l := listenUI(t)
		u.toggleListen()
		u.Drain()
		act(u, a)
		u.Drain()
		if got := l.log(); len(got) < 2 || got[len(got)-1] != "stop" || u.cam.listening {
			t.Errorf("%s: calls %v listening %v: the sound must stop", name, got, u.cam.listening)
		}
	}
}

func TestListen_VolumeSaved(t *testing.T) {
	u, _, l := listenUI(t)
	u.setVolume(0.4)
	u.Drain()
	if l.volume != 0.4 || LoadSettings(u.d.Settings.path).Volume() != 0.4 {
		t.Fatalf("volume %v saved %v", l.volume, LoadSettings(u.d.Settings.path).Volume())
	}
}
