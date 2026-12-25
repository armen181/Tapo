package gui

import (
	"time"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

// Listen plays a camera's audio (internal/audio.Listener).
type Listen interface {
	Start(d tapo.Device, q relay.Quality) error
	Stop()
	SetVolume(v float64)
}

// toggleListen starts or stops listening to the current camera.
func (u *UI) toggleListen() {
	if u.cam.listening {
		u.stopListening()
		return
	}
	l := u.d.Listen
	d, ok := u.device(u.cameraID)
	if l == nil || !ok {
		return
	}
	u.cam.listening = true
	q, vol := u.cameraQuality(d.DeviceID), u.d.Settings.Volume()
	u.run(func() func() {
		l.SetVolume(vol)
		err := l.Start(d, q)
		return func() {
			if err != nil {
				u.cam.listening = false
				u.toastFor("Couldn't play the sound: "+err.Error(), 4*time.Second)
			}
		}
	})
}

// stopListening silences the camera (switching, leaving, signing out).
func (u *UI) stopListening() {
	if !u.cam.listening {
		return
	}
	u.cam.listening = false
	if l := u.d.Listen; l != nil {
		u.run(func() func() { l.Stop(); return nil })
	}
}

// setVolume changes and remembers the volume (0..1).
func (u *UI) setVolume(v float64) {
	v = min(max(v, 0), 1)
	u.d.Settings.SetVolume(v)
	if l := u.d.Listen; l != nil {
		u.run(func() func() { l.SetVolume(v); return nil })
	}
	u.saveSettings()
}
