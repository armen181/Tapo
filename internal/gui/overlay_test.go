package gui

import (
	"image/color"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/video"
)

func TestOverlay_AutoHide(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	u.d.Now = c.now
	f := feeds.feed(a.cams[0].DeviceID)
	f.status = video.Status{State: video.Playing}
	u.OpenCamera(a.cams[0].DeviceID)
	u.pointerMoved()
	t0 := c.now()
	if !u.overlayVisible(t0.Add(2900 * time.Millisecond)) {
		t.Fatal("hidden 2.9 s after a move")
	}
	if u.overlayVisible(t0.Add(3100 * time.Millisecond)) {
		t.Fatal("still shown 3.1 s after a move while playing")
	}
	f.status = video.Status{State: video.Connecting}
	if !u.overlayVisible(t0.Add(time.Hour)) {
		t.Fatal("hidden while connecting")
	}
}

func TestOverlay_DoubleClickFullscreen(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var calls []bool
	u.d.Fullscreen = func(on bool) { calls = append(calls, on) }
	u.OpenCamera(a.cams[0].DeviceID)
	u.onVideoClicks(1)
	if len(calls) != 0 || u.fullscreen {
		t.Fatalf("single click toggled fullscreen: %v", calls)
	}
	u.onVideoClicks(2)
	u.onVideoClicks(2)
	if len(calls) != 2 || !calls[0] || calls[1] || u.fullscreen {
		t.Fatalf("double clicks: calls %v fullscreen %v", calls, u.fullscreen)
	}
}

func TestWindowModeSync(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var calls []bool
	u.d.Fullscreen = func(on bool) { calls = append(calls, on) }
	u.OpenCamera(a.cams[0].DeviceID)
	u.setFullscreen(true)
	u.setWindowMode(false) // the window manager took the window out of fullscreen
	if u.fullscreen || len(calls) != 1 {
		t.Fatalf("fullscreen %v calls %v", u.fullscreen, calls)
	}
	u.escape()
	if u.Screen() != ScreenCameras {
		t.Fatalf("Esc after leaving fullscreen by the window manager: screen %v", u.Screen())
	}
	u.setWindowMode(true) // and into it (e.g. F11 of the window manager)
	if !u.fullscreen || len(calls) != 1 {
		t.Fatalf("fullscreen %v calls %v", u.fullscreen, calls)
	}
}

func TestQualityToggle_SwitchesFeed(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	feeds.perQuality = true
	id := a.cams[0].DeviceID
	u.OpenCamera(id)
	hd, sd := feeds.feedQ(id, relay.QualityHD), feeds.feedQ(id, relay.QualitySD)
	if acq, _ := hd.counts(); acq != 1 {
		t.Fatalf("HD acquired %d times on opening", acq)
	}
	u.toggleQuality()
	u.Drain()
	if _, rel := hd.counts(); rel != 1 || hd.releasedNow != 1 {
		t.Fatalf("HD released %d times (%d at once), want 1 at once", rel, hd.releasedNow)
	}
	if acq, _ := sd.counts(); acq != 1 {
		t.Fatalf("SD acquired %d times", acq)
	}
	if got := LoadSettings(u.d.Settings.path).Quality[id]; got != "VGA" {
		t.Fatalf("saved quality %q, want VGA", got)
	}
	u.toggleQuality()
	u.Drain()
	if acq, _ := hd.counts(); acq != 2 || u.cameraQuality(id) != relay.QualityHD {
		t.Fatalf("back to HD: acquired %d, quality %v", acq, u.cameraQuality(id))
	}
}

func TestScreens_Overlay(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	id := a.cams[0].DeviceID
	f := feeds.feed(id)
	f.fps = 15
	u.OpenCamera(id)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.cam.lastMove = time.Now()
	shoot(t, u, 1280, 800, "camera-overlay")
	u.cam.lastMove = time.Now().Add(-time.Minute)
	shoot(t, u, 1280, 800, "camera-overlay-hidden")
	u.cam.lastMove = time.Now()
	u.cam.panelInit, u.cam.panelOpen, u.cam.panelTab = true, true, tabInfo
	u.cam.panelSheet = sheetState{on: true, wasOn: true, f: fade{on: true}}
	shoot(t, u, 1280, 800, "camera-info")
	shoot(t, u, 400, 700, "camera-info-400")
	u.cam.panelOpen = false
	u.setFullscreen(true)
	shoot(t, u, 1280, 800, "camera-fullscreen")
}
