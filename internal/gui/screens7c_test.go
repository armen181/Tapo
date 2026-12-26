package gui

import (
	"image/color"
	"testing"
	"time"

	"tapo-go/internal/video"
)

// TestScreens_Stage7c renders the stage 7c screens in both appearances
// (spec "Stage 7c: Testing"); TAPO_SCREENSHOTS=1.
func TestScreens_Stage7c(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		restoreColours(t)
		u, a, feeds := signedInUI(t, 4)
		u.d.Settings.Appearance = look
		f := feeds.feed(a.cams[0].DeviceID)
		f.thumb = testPicture(640, 360, color.RGBA{220, 120, 60, 255})
		f.avail, f.availAt = video.Offline, time.Now().Add(-26*time.Hour)
		f.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(time.Hour)}
		f.canRetry = true
		u.OpenCamera(a.cams[0].DeviceID)
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-offline-camera-"+look)
		g := feeds.feed(a.cams[1].DeviceID)
		g.status = video.Status{State: video.Failed, RetryAt: time.Now().Add(9 * time.Second)}
		g.canRetry = true
		u.OpenCamera(a.cams[1].DeviceID)
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-failed-camera-"+look)

		h := feeds.feed(a.cams[2].DeviceID)
		h.frame, h.status = testPicture(1280, 720, color.RGBA{60, 160, 220, 255}), video.Status{State: video.Playing}
		u.OpenCamera(a.cams[2].DeviceID)
		u.d.OpenFolder = func(string) error { return nil }
		u.pointerMoved()
		frame(u, 1280, 800)
		u.showSnapCard(h.frame, "/home/me/Pictures/Tapo/avto-20261226-101500.png")
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-snapshot-card-"+look)
	}
}
