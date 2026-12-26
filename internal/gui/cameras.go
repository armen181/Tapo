package gui

import (
	"context"
	"fmt"
	"slices"
	"time"

	"gioui.org/widget"

	"tapo-go/internal/tapo"
)

const (
	listOnEnter = time.Minute     // re-fetch the device list on entering after this
	listEvery   = 5 * time.Minute // and this often while the cameras screen is shown
)

// initCameras keeps pictures and the device list fresh while the cameras
// screen is shown.
func (u *UI) initCameras() {
	u.onEnter[ScreenCameras] = func() {
		if u.d.Now().Sub(u.recent.at) > recentAgain {
			u.reloadRecent()
		}
		if u.d.Refresher != nil {
			u.d.Refresher.Start(u.d.Account.Cameras())
		}
		if u.d.Now().Sub(u.lastList) > listOnEnter {
			u.refreshList()
		}
	}
	u.onLeave[ScreenCameras] = func() {
		if u.d.Refresher != nil {
			u.d.Refresher.Stop()
		}
	}
}

// refreshList re-fetches the device list in the background; new cameras
// appear and the refresher learns about them.
func (u *UI) refreshList() {
	if u.listing {
		return
	}
	u.listing, u.lastList = true, u.d.Now()
	before := cameraIDs(u.d.Account.Cameras())
	u.run(func() func() {
		err := u.d.Account.Refresh(context.Background())
		return func() {
			u.listing = false
			if err != nil && u.live.spin { // a refresh the user asked for
				u.toastErr("Couldn't refresh the cameras: " + friendly(err))
			}
			if err != nil || u.screen != ScreenCameras {
				return
			}
			cams := u.d.Account.Cameras()
			if u.d.Refresher != nil && !slices.Equal(before, cameraIDs(cams)) {
				u.d.Refresher.Start(cams)
			}
		}
	})
}

func cameraIDs(cams []tapo.Device) []string {
	ids := make([]string, len(cams))
	for i, d := range cams {
		ids[i] = d.DeviceID
	}
	return ids
}

// humanAgo says how long ago something happened, for "Updated … ago".
func humanAgo(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	case d < 48*time.Hour:
		return "1 day ago"
	default:
		return fmt.Sprintf("%d days ago", int(d/(24*time.Hour)))
	}
}

// device finds a camera by id.
func (u *UI) device(id string) (tapo.Device, bool) {
	for _, d := range u.d.Account.Cameras() {
		if d.DeviceID == id {
			return d, true
		}
	}
	return tapo.Device{}, false
}

func (u *UI) cardButton(id string) *widget.Clickable {
	if u.cards == nil {
		u.cards = map[string]*widget.Clickable{}
	}
	b, ok := u.cards[id]
	if !ok {
		b = new(widget.Clickable)
		u.cards[id] = b
	}
	return b
}

func (u *UI) thumbCache(id string) *imgCache {
	if u.thumbs == nil {
		u.thumbs = map[string]*imgCache{}
	}
	c, ok := u.thumbs[id]
	if !ok {
		c = new(imgCache)
		u.thumbs[id] = c
	}
	return c
}
