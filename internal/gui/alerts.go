package gui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/armen181/Tapo/internal/tapo"
)

// Alerts reports new events while signed in (internal/events.Poller).
type Alerts interface {
	Start(onNew func([]tapo.Event))
	Stop()
}

// startAlerts begins watching for new events (signed in).
func (u *UI) startAlerts() {
	if u.d.Alerts == nil || u.alertsOn {
		return
	}
	u.alertsOn = true
	gen := u.signGen
	u.d.Alerts.Start(func(evs []tapo.Event) {
		u.post(func() {
			if gen == u.signGen && u.alertsOn { // not a poll from before signing out
				u.handleNewEvents(evs)
			}
		})
	})
}

// stopAlerts ends watching (signing out).
func (u *UI) stopAlerts() {
	if u.d.Alerts == nil || !u.alertsOn {
		return
	}
	u.alertsOn = false
	a := u.d.Alerts
	u.run(func() func() { a.Stop(); return nil }) // Stop waits for a poll in flight
}

// handleNewEvents counts new events of cameras with alerts on and shows
// one notification for them.
func (u *UI) handleNewEvents(evs []tapo.Event) {
	var mine []tapo.Event
	for _, e := range evs {
		if u.screen == ScreenCamera && e.DeviceID == u.cam.ev.id && !u.cam.ev.loading {
			u.loadCamEvents(e.DeviceID) // the inspector lists them
		}
		if u.d.Settings.AlertOn(e.DeviceID) {
			mine = append(mine, e)
		}
	}
	if len(mine) == 0 {
		return
	}
	if u.screen == ScreenCameras {
		u.reloadRecent()
	}
	if u.screen == ScreenEvents {
		u.addNewestEvents() // they show up on top; loaded pages stay
	} else {
		u.newEvents += len(mine)
		u.evs.stale = true
	}
	notify := u.d.Notify
	if notify == nil {
		return
	}
	title, body := alertText(mine)
	open := func() { u.ShowEvents() }
	if len(mine) == 1 {
		e := mine[0]
		open = func() { u.OpenEvent(e) }
	}
	gen := u.signGen
	onClick := func() {
		u.post(func() {
			if gen != u.signGen { // clicked after signing out (or into another account)
				return
			}
			if u.d.Raise != nil {
				u.d.Raise()
			}
			open()
		})
	}
	u.run(func() func() {
		_ = notify(title, body, onClick) // no notification tool: the badge still counts
		return nil
	})
}

// alertText is the notification for new events.
func alertText(evs []tapo.Event) (title, body string) {
	if len(evs) == 1 {
		e := evs[0]
		return tapo.KindLabel(e.Kinds) + " at " + e.Camera, e.Time.Format("15:04")
	}
	seen := map[string]bool{}
	var cams []string
	for _, e := range evs {
		if !seen[e.Camera] {
			seen[e.Camera] = true
			cams = append(cams, e.Camera)
		}
	}
	sort.Strings(cams)
	return fmt.Sprintf("%d new events", len(evs)), strings.Join(cams, ", ")
}

// toggleAlerts switches this camera's desktop alerts (an app setting).
func (u *UI) toggleAlerts() {
	id := u.cameraID
	u.d.Settings.SetAlert(id, !u.d.Settings.AlertOn(id))
	u.saveSettings()
	u.redraw()
}
