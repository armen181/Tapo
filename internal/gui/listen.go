package gui

import (
	"time"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

// Listen plays a camera's audio (internal/audio.Listener).
type Listen interface {
	Start(d tapo.Device, q relay.Quality) error
	Stop()
	SetVolume(v float64)
	Active() bool // false once the sound stopped (e.g. the stream ended)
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
	u.cam.listening, u.cam.listenStarting = true, true
	u.cam.listenGen++
	gen := u.cam.listenGen
	q, vol := u.cameraQuality(d.DeviceID), u.d.Settings.Volume()
	u.runChained(&u.cam.listenTail, func() func() {
		l.SetVolume(vol)
		err := l.Start(d, q)
		return func() {
			if gen != u.cam.listenGen {
				return // stopped meanwhile (another start may be on its way)
			}
			u.cam.listenStarting = false
			if err != nil {
				u.cam.listening = false
				u.toastFor("Couldn't play the sound: "+err.Error(), 4*time.Second)
			}
		}
	})
}

// stopListening silences the camera (switching, leaving, signing out). It
// runs after a Start still on its way, never before it.
func (u *UI) stopListening() {
	if !u.cam.listening {
		return
	}
	u.cam.listening, u.cam.listenStarting = false, false
	u.cam.listenGen++
	if l := u.d.Listen; l != nil {
		u.runChained(&u.cam.listenTail, func() func() { l.Stop(); return nil })
	}
}

// followListener turns the button off when the sound stopped by itself.
func (u *UI) followListener() {
	if l := u.d.Listen; l != nil && u.cam.listening && !u.cam.listenStarting && !l.Active() {
		u.cam.listening = false
	}
}

// applyVolume changes the volume at once (it doesn't block).
func (u *UI) applyVolume(v float64) {
	v = min(max(v, 0), 1)
	u.d.Settings.SetVolume(v)
	if l := u.d.Listen; l != nil {
		l.SetVolume(v)
	}
}

// setVolume changes and remembers the volume (0..1).
func (u *UI) setVolume(v float64) {
	u.applyVolume(v)
	u.saveSettings()
}
