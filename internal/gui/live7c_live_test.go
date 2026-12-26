package gui

import (
	"image/png"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// TestLive_Stage7c checks stage 7c against the real account, read-only:
// zoom on Padest's HD picture, a snapshot card (the snapshot goes to a temp
// folder), the quick switcher, and stepping through real events to a clip's
// end (TAPO_LIVE=1). No camera setting is changed.
func TestLive_Stage7c(t *testing.T) {
	if os.Getenv("TAPO_LIVE") != "1" {
		t.Skip("set TAPO_LIVE=1 to run against your real cameras")
	}
	t.Setenv("TAPO_SCREENSHOTS", "1")
	ffmpeg, err := video.FindFFmpeg(runtime.GOOS, "", exec.LookPath, func(p string) bool { _, err := os.Stat(p); return err == nil }, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	client := tapo.NewClient()
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP})
	defer acc.Close()
	feeds := video.NewFeeds(acc, ffmpeg, t.TempDir())
	defer feeds.Close()
	snaps := t.TempDir()
	u := NewUI(Deps{Account: acc, Feeds: liveFeeds{feeds}, Settings: LoadSettings(t.TempDir() + "/s.json"),
		SnapshotDir: snaps,
		Events: func() Events {
			if e := acc.Events(); e != nil {
				return e
			}
			return nil
		},
		NewClip: func(e tapo.Event) Clip {
			url, err := tapo.ClipURL(e.Clip, acc.Keeper().Session())
			if err != nil {
				return nil
			}
			return video.NewClip(ffmpeg, url, e.Clip.Duration, nil)
		},
		OpenFolder: func(string) error { return nil }, // shown, not used
	})
	u.recordTexts = true
	u.Start()
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen %v (sign in with tapo-go login first)", u.Screen())
	}
	var padest tapo.Device
	for _, d := range acc.Cameras() {
		if strings.EqualFold(d.Name(), "Padest") {
			padest = d
		}
	}
	if padest.DeviceID == "" {
		t.Fatal("no Padest")
	}
	pump := func(d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			u.Drain()
			frame(u, 1280, 800)
		}
	}

	// 1. Padest in HD, zoomed 2× toward the centre.
	u.OpenCamera(padest.DeviceID)
	if u.cameraQuality(padest.DeviceID) != relay.QualityHD {
		u.toggleQuality()
	}
	deadline := time.Now().Add(40 * time.Second)
	for u.camFeed == nil || u.camFeed.Status().State != video.Playing || u.camFeed.Frame() == nil {
		if time.Now().After(deadline) {
			t.Fatalf("Padest never played: %+v", u.camFeed.Status())
		}
		pump(200 * time.Millisecond)
	}
	pump(2 * time.Second)
	fsz := u.camFeed.Frame().Bounds().Size()
	u.pointerMoved()
	u.zoomBy(2, u.zoomCentre())
	pump(600 * time.Millisecond)
	if w, pw := u.cam.zoom.dest.Dx(), u.cam.picRect.Dx(); w < pw*19/10 {
		t.Errorf("zoom: frame drawn %d wide over a %d picture, want about 2×", w, pw)
	}
	shoot(t, u, 1280, 800, "live-7c-zoom")
	t.Logf("zoom: Padest %v at 2×, drawn %v", fsz, u.cam.zoom.dest)

	// 2. A snapshot while zoomed: the card, and the whole frame on disk.
	u.snapshot()
	pump(time.Second)
	if !u.snap.on {
		t.Fatalf("no snapshot card (toast %q)", u.toast)
	}
	shoot(t, u, 1280, 800, "live-7c-snapshot-card")
	f, err := os.Open(u.snap.path)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Size() != fsz {
		t.Errorf("snapshot %v, want the whole frame %v", img.Bounds().Size(), fsz)
	}
	t.Logf("snapshot: %s %v", u.snap.path, img.Bounds().Size())

	// 3. The quick switcher: "mej" → mejtex.
	u.openSwitcher()
	u.switcher.q.SetText("mej")
	pump(300 * time.Millisecond)
	if len(u.switcher.items) == 0 || !strings.EqualFold(u.switcher.items[0].label, "mejtex") {
		t.Fatalf("switcher results %v", labels(u.switcher.items))
	}
	shoot(t, u, 1280, 800, "live-7c-switcher")
	u.pickSwitch(u.switcher.items[0], false)
	pump(time.Second)
	if d, _ := u.device(u.cameraID); !strings.EqualFold(d.Name(), "mejtex") {
		t.Errorf("switcher opened %q", d.Name())
	}

	// 4. Events: step to an older event with a clip and play it to the end.
	u.ShowEvents()
	for end := time.Now().Add(30 * time.Second); len(u.evs.shown) == 0 && time.Now().Before(end); {
		pump(300 * time.Millisecond)
	}
	if len(u.evs.shown) == 0 {
		t.Skip("no events in the last 7 days")
	}
	u.selectEvent(u.evs.shown[0])
	steps := 0
	for u.ev.e.Clip == nil && u.stepEvent(1) {
		steps++
	}
	pump(300 * time.Millisecond)
	if u.ev.clip == nil {
		t.Skip("no event with a clip")
	}
	t.Logf("events: %d listed, stepped %d to %s %s (%v)", len(u.evs.shown), steps, u.ev.e.Camera, u.ev.e.Time.Format("15:04"), u.ev.e.Clip.Duration)
	for end := time.Now().Add(30 * time.Second); u.ev.clip.State() != video.ClipPlaying && time.Now().Before(end); {
		pump(200 * time.Millisecond)
	}
	u.seekClip(0.96)
	for end := time.Now().Add(45 * time.Second); u.ev.clip.State() != video.ClipEnded && time.Now().Before(end); {
		pump(300 * time.Millisecond)
	}
	if st := u.ev.clip.State(); st != video.ClipEnded {
		t.Fatalf("the clip didn't end: state %v err %v", st, u.ev.clip.Err())
	}
	pump(300 * time.Millisecond)
	if !hasText(u, "Replay") {
		t.Errorf("no Replay at the clip's end (texts %q)", u.lastTexts)
	}
	shoot(t, u, 1280, 800, "live-7c-clip-end")
	u.ShowCameras()
	u.Drain()
}
