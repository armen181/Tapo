package gui

import (
	"image/color"
	"testing"
	"time"

	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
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
			if i == 2 {
				f.avail, f.availAt = video.Offline, time.Now().Add(-2*time.Hour)
			}
		}
		u.ShowSettings()
		u.ShowCameras()
		u.Drain()
		frame(u, 1280, 820)
		u.Drain()
		shoot(t, u, 1280, 820, "7b-live-1280-"+look)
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
		u.ShowGrid()
		u.Drain()
		frame(u, 1280, 820)
		shoot(t, u, 1280, 820, "7b-grid-1280-"+look)
	}
}
