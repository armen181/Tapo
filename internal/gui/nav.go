package gui

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
)

// Screen is what the window shows.
type Screen int

const (
	ScreenStarting Screen = iota
	ScreenSignIn
	ScreenCameras
	ScreenCamera
	ScreenGrid
	ScreenNoFFmpeg
	ScreenOffline
	ScreenEvents
	ScreenEvent
)

func (s Screen) String() string {
	return [...]string{"starting", "signin", "cameras", "camera", "grid", "no-ffmpeg", "offline", "events", "event"}[s]
}

const savedNotice = "Couldn't save your sign-in to the system keychain; you'll sign in again next time."

// Start begins: FFmpeg check, then restoring the saved session.
func (u *UI) Start() {
	u.checkAppearance()
	if u.d.FFmpegErr != nil {
		u.setScreen(ScreenNoFFmpeg)
		return
	}
	u.restore()
}

func (u *UI) restore() {
	u.setScreen(ScreenStarting)
	u.runAccount(func() func() {
		err := u.d.Account.Restore(context.Background())
		email := ""
		if errors.Is(err, store.ErrSignedOut) {
			email = u.d.Account.LastEmail() // expired: who was signed in
		}
		return func() {
			if email != "" && u.signin.email.Text() == "" {
				u.signin.email.SetText(email)
			}
			switch {
			case err == nil:
				u.offline = offlineState{}
				u.lastList = u.d.Now()
				u.setScreen(ScreenCameras)
				u.startAlerts()
			case errors.Is(err, account.ErrOffline):
				u.offline.attempt++
				u.offline.err = err
				u.offline.retryAt = u.d.Now().Add(offlineBackoff(u.offline.attempt))
				u.setScreen(ScreenOffline)
			case errors.Is(err, store.ErrSignedOut), errors.Is(err, store.ErrKeychain):
				u.setScreen(ScreenSignIn)
			default:
				u.signin.err = "Couldn't restore your session: " + friendly(err)
				u.setScreen(ScreenSignIn)
			}
		}
	})
}

// SignIn signs in in the background; the form shows a spinner meanwhile.
func (u *UI) SignIn(email, pass string, remember bool) {
	if u.signin.busy {
		return
	}
	u.signin.busy, u.signin.err = true, ""
	u.runAccount(func() func() {
		err := u.d.Account.SignIn(context.Background(), email, pass, remember)
		return func() {
			u.signin.busy = false
			if err != nil {
				u.signin.err = friendly(err)
				return
			}
			u.signin.password.SetText("")
			u.notice = ""
			if remember && !u.d.Account.Status().Saved {
				u.notice = savedNotice
			}
			u.lastList = u.d.Now()
			u.setScreen(ScreenCameras)
			u.startAlerts()
		}
	})
}

// SignOut returns to the sign-in screen at once and signs out behind it.
func (u *UI) SignOut() {
	u.closeMenu()
	u.closeDialog()
	u.stopAlerts()
	u.signGen++
	u.newEvents = 0
	if email := u.d.Account.Status().Email; email != "" {
		u.signin.email.SetText(email) // most likely the account signing in again
	}
	u.setScreen(ScreenSignIn)
	u.runAccount(func() func() {
		err := u.d.Account.SignOut()
		if c, ok := u.d.Feeds.(interface{ ClearThumbs() }); ok {
			c.ClearThumbs() // the next account starts without these pictures
		}
		if err == nil {
			return nil
		}
		return func() { u.toastFor("Couldn't sign out completely: "+friendly(err), 5*time.Second) }
	})
}

// OpenCamera shows one camera full size.
func (u *UI) OpenCamera(id string) {
	if u.screen == ScreenCamera { // already watching: switch in place (keeps fullscreen, cross-fades)
		u.switchCamera(id)
		return
	}
	switch u.screen {
	case ScreenCameras, ScreenGrid, ScreenEvents, ScreenEvent:
		u.back = u.screen
	}
	u.leave(u.screen)
	u.cameraID = id
	if u.screen != ScreenCamera {
		u.startTransition(u.screen, ScreenCamera)
	}
	u.lastScreen, u.screen = u.screen, ScreenCamera
	u.enter(ScreenCamera)
	u.updateTitle()
}

// ShowGrid shows the 2x2 grid; ShowCameras the camera list.
func (u *UI) ShowGrid()    { u.setScreen(ScreenGrid) }
func (u *UI) ShowCameras() { u.setScreen(ScreenCameras) }

// Back goes to the previous screen (Esc).
func (u *UI) Back() {
	switch u.screen {
	case ScreenCamera:
		switch u.back {
		case ScreenGrid:
			u.setScreen(ScreenGrid)
		case ScreenEvents, ScreenEvent: // "Open live view": back to the events
			u.setScreen(ScreenEvents)
		default:
			u.setScreen(ScreenCameras)
		}
	case ScreenGrid, ScreenEvents:
		u.setScreen(ScreenCameras)
	case ScreenEvent:
		u.setScreen(ScreenEvents)
	}
}

func (u *UI) setScreen(s Screen) {
	if u.screen == s {
		return
	}
	u.leave(u.screen)
	u.startTransition(u.screen, s)
	u.lastScreen, u.screen = u.screen, s
	u.rememberLiveView(s)
	u.enter(s)
	u.updateTitle()
	u.redraw()
}

func (u *UI) enter(s Screen) {
	if f := u.onEnter[s]; f != nil {
		f()
	}
}

func (u *UI) leave(s Screen) {
	if f := u.onLeave[s]; f != nil {
		f()
	}
}

// friendly turns an error into a sentence for the user.
func friendly(err error) string {
	var se *relay.StatusError
	if errors.As(err, &se) && se.Reason != "" {
		if se.Permanent() {
			return "The camera is offline"
		}
		return strings.ToUpper(se.Reason[:1]) + se.Reason[1:]
	}
	var apiErr *tapo.APIError
	if errors.As(err, &apiErr) && apiErr.Msg != "" {
		return apiErr.Msg
	}
	return err.Error()
}

// toastFor shows a short message at the bottom for d.
func (u *UI) toastFor(msg string, d time.Duration) {
	u.toast, u.toastUntil, u.toastIsErr = msg, u.d.Now().Add(d), false
	u.redraw()
}
