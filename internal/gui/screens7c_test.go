package gui

import (
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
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
		u.Drain() // the grey copy is made in the background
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

func TestScreens_Stage7cEvents(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		restoreColours(t)
		u, _, _ := eventsUI(t, 12)
		u.d.Settings.Appearance = look
		clip := &fakeClip{dur: 16 * time.Second, pos: 16 * time.Second, frame: testPicture(1280, 720, color.RGBA{60, 160, 220, 255}), state: video.ClipEnded}
		u.d.NewClip = func(tapo.Event) Clip { return clip }
		u.ShowEvents()
		u.Drain()
		frame(u, 1280, 800)
		u.Drain()
		u.OpenEvent(u.evs.shown[2]) // has a clip
		clip.mu.Lock()
		clip.state = video.ClipEnded // opening plays it
		clip.mu.Unlock()
		frame(u, 1280, 800)
		u.Drain()
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-clip-end-"+look)
	}
}

func TestScreens_Stage7cSwitcher(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		restoreColours(t)
		u, a, feeds := signedInUI(t, 10)
		u.d.Settings.Appearance = look
		feeds.feed(a.cams[2].DeviceID).avail = video.Offline
		frame(u, 1280, 800)
		u.openSwitcher()
		u.switcher.q.SetText("a")
		frame(u, 1280, 800)
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-switcher-"+look)
	}
}

func TestScreens_Stage7cZoom(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		restoreColours(t)
		u, a, feeds := signedInUI(t, 4)
		u.d.Settings.Appearance = look
		f := feeds.feed(a.cams[0].DeviceID)
		f.frame, f.status = testPicture(1280, 720, color.RGBA{60, 160, 220, 255}), video.Status{State: video.Playing}
		u.OpenCamera(a.cams[0].DeviceID)
		u.pointerMoved()
		frame(u, 1280, 800)
		u.zoomBy(2, f32.Pt(400, 300))
		frame(u, 1280, 800)
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-zoom-"+look)
	}
}

func TestScreens_Stage7cUnseen(t *testing.T) {
	for _, look := range []string{"dark", "light"} {
		restoreColours(t)
		u, _, _ := eventsUI(t, 12)
		u.d.Settings.Appearance = look
		u.d.Settings.EventsSeenAt = evNow.Add(-5 * time.Hour)
		u.ShowEvents()
		u.Drain()
		frame(u, 1280, 800)
		u.Drain()
		frame(u, 1280, 800)
		shoot(t, u, 1280, 800, "7c-events-unseen-"+look)
	}
}
