package gui

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// TestScreens_Stage7b renders the mac-style screens in both appearances
// (TAPO_SCREENSHOTS=1), for a person to look at.
func TestScreens_Stage7b(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		restoreColours(t)
		u, a, _ := eventsUI(t, 20)
		u.d.Settings.Appearance = look
		feeds := u.d.Feeds.(*fakeFeeds)
		tints := []color.RGBA{{220, 120, 60, 255}, {60, 160, 220, 255}, {120, 200, 90, 255}, {200, 80, 160, 255}, {230, 200, 70, 255}}
		for i, d := range a.cams {
			f := feeds.feed(d.DeviceID)
			f.thumb, f.thumbAt = testPicture(640, 360, tints[i%len(tints)]), time.Now().Add(-time.Duration(i)*40*time.Second)
			f.avail = video.Online
			if i == 2 {
				f.avail, f.availAt = video.Offline, time.Now().Add(-2*time.Hour)
			}
		}
		u.ShowGrid() // leave and re-enter Live: the strip reloads
		u.ShowCameras()
		u.Drain()
		frame(u, 1280, 820)
		u.Drain()
		shoot(t, u, 1280, 820, "7b-live-1280-"+look)
		for _, w := range []int{800, 1920} {
			frame(u, w, 1000)
			shoot(t, u, w, 1000, fmt.Sprintf("7b-live-%d-%s", w, look))
		}
		frame(u, 420, 820)
		shoot(t, u, 420, 820, "7b-live-420-"+look)
		u.toggleSidebar()
		frame(u, 420, 820)
		shoot(t, u, 420, 820, "7b-live-420-sidebar-"+look)
		u.toggleSidebar()

		clip := &fakeClip{dur: 16 * time.Second, pos: 6 * time.Second, frame: testPicture(1280, 720, color.RGBA{60, 160, 220, 255}), state: video.ClipPlaying}
		u.d.NewClip = func(tapo.Event) Clip { return clip }
		u.ShowEvents()
		u.Drain()
		frame(u, 1280, 820)
		u.selectEvent(u.evs.items[0])
		frame(u, 1280, 820)
		u.Drain()
		shoot(t, u, 1280, 820, "7b-events-1280-"+look)
		for _, w := range []int{800, 1920} {
			frame(u, w, 1000)
			shoot(t, u, w, 1000, fmt.Sprintf("7b-events-%d-%s", w, look))
		}
		for i, d := range a.cams {
			f := feeds.feed(d.DeviceID)
			f.frame = testPicture(1280, 720, tints[i%len(tints)])
			if i != 2 {
				f.status = video.Status{State: video.Playing}
			}
		}
		u.ShowGrid()
		u.Drain()
		now := time.Now()
		u.d.Now = func() time.Time { return now.Add(10 * time.Second) } // every cell started
		frame(u, 1280, 820)
		shoot(t, u, 1280, 820, "7b-grid-1280-"+look)
		u.kbd = true // the keyboard is in use: every cell's pill shows
		frame(u, 1280, 820)
		shoot(t, u, 1280, 820, "7b-grid-1280-pills-"+look)
		u.kbd = false
		u.d.Now = time.Now

		// Preferences.
		for _, tab := range []int{prefsAppearance, prefsNotifications, prefsAbout} {
			u.openPrefs(tab)
			frame(u, 1280, 820)
			shoot(t, u, 1280, 820, "7b-prefs-"+prefsTabNames[tab]+"-"+look)
		}
		u.closePrefs()

		// The camera view: glass capsules over the video, then the inspector.
		u.OpenCamera(a.cams[0].DeviceID)
		u.Drain()
		u.pointerMoved()
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7b-camera-1280-"+look)
		u.togglePanel()
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7b-camera-inspector-1280-"+look)
		frame(u, 900, 700)
		shoot(t, u, 900, 700, "7b-camera-inspector-900-"+look)
		u.togglePanel()
		u.Back()
	}
}
