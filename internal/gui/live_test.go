package gui

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"tapo-go/internal/account"
	"tapo-go/internal/relay"
	"tapo-go/internal/store"
	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

type liveFeeds struct{ *video.Feeds }

func (l liveFeeds) Get(d tapo.Device, q relay.Quality) Feed { return l.Feeds.Get(d, q) }

// TestLive_Screens runs the real app logic against the user's cameras
// (saved keychain sign-in, real relay, real FFmpeg) and screenshots it.
// TAPO_LIVE=1 enables it; TAPO_LIVE_HOLD=<seconds> keeps the grid playing
// longer (for resource checks).
func TestLive_Screens(t *testing.T) {
	if os.Getenv("TAPO_LIVE") != "1" {
		t.Skip("set TAPO_LIVE=1 to run against your real cameras")
	}
	t.Setenv("TAPO_SCREENSHOTS", "1")
	ffmpeg, err := video.FindFFmpeg(runtime.GOOS, "", exec.LookPath, func(p string) bool { _, err := os.Stat(p); return err == nil }, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	client := tapo.NewClient()
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP, Logf: t.Logf})
	defer acc.Close()
	feeds := video.NewFeeds(acc, ffmpeg, t.TempDir())
	defer feeds.Close()
	u := NewUI(Deps{Account: acc, Feeds: liveFeeds{feeds}, Settings: LoadSettings(t.TempDir() + "/s.json"), SnapshotDir: t.TempDir()})
	u.Start()
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen %v (sign in with tapo-go login first)", u.Screen())
	}
	shoot(t, u, 1280, 800, "live-cameras")

	var padest tapo.Device
	for _, d := range acc.Cameras() {
		if strings.EqualFold(d.Name(), "padest") {
			padest = d
		}
	}
	if padest.DeviceID == "" {
		t.Fatal("no camera named Padest")
	}
	u.OpenCamera(padest.DeviceID)
	f := feeds.Get(padest, relay.QualityHD)
	deadline := time.Now().Add(30 * time.Second)
	for f.Status().State != video.Playing {
		if time.Now().After(deadline) {
			t.Fatalf("Padest never played: %+v", f.Status())
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Logf("Padest playing after %v", 30*time.Second-time.Until(deadline))
	time.Sleep(8 * time.Second)
	if img := f.Frame(); img == nil || img.Bounds().Dx() != 1280 {
		t.Fatalf("Padest frame %v", img)
	}
	shoot(t, u, 1280, 800, "live-camera-padest")
	u.Back()

	u.ShowGrid()
	hold := 14 * time.Second
	if s, err := strconv.Atoi(os.Getenv("TAPO_LIVE_HOLD")); err == nil {
		hold = time.Duration(s) * time.Second
	}
	for end := time.Now().Add(hold); time.Now().Before(end); time.Sleep(250 * time.Millisecond) {
		frame(u, 1280, 800)
	}
	shoot(t, u, 1280, 800, "live-grid")
	u.ShowCameras()
	_ = context.Background()
}
