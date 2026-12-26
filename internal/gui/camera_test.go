package gui

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/video"
)

func signedInUI(t *testing.T, cams int) (*UI, *fakeAccount, *fakeFeeds) {
	t.Helper()
	a := newFakeAccount(cams)
	a.restoreErr = nil
	u, feeds := newTestUI(t, a)
	u.Start()
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen = %v", u.Screen())
	}
	return u, a, feeds
}

func TestCameraView_AcquiresFeed(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	if u.Screen() != ScreenCamera {
		t.Fatalf("screen = %v", u.Screen())
	}
	if acq, _ := feeds.feed(a.cams[0].DeviceID).counts(); acq != 1 {
		t.Fatalf("acquired %d times", acq)
	}
	for _, c := range a.cams[1:] {
		if acq, _ := feeds.feed(c.DeviceID).counts(); acq != 0 {
			t.Fatalf("%s acquired", c.Alias)
		}
	}
}

func TestCameraView_BackReleasesFeed(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Back()
	if acq, rel := feeds.feed(a.cams[0].DeviceID).counts(); acq != 1 || rel != 1 || u.Screen() != ScreenCameras {
		t.Fatalf("acquired %d released %d screen %v", acq, rel, u.Screen())
	}
}

func TestCameraView_SwitchQuickly(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Back()
	u.OpenCamera(a.cams[1].DeviceID)
	u.Back()
	frame(u, 800, 600)
	for _, c := range a.cams[:2] {
		if acq, rel := feeds.feed(c.DeviceID).counts(); acq != 1 || rel != 1 {
			t.Fatalf("%s: acquired %d released %d", c.Alias, acq, rel)
		}
	}
}

func TestSaveSnapshot(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Tapo")
	at := time.Date(2026, 12, 25, 18, 30, 5, 0, time.Local)
	path, err := saveSnapshot(dir, "padest", testPicture(160, 120, color.RGBA{200, 100, 50, 255}), at)
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, "padest-20261225-183005.png") {
		t.Fatalf("path = %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds() != image.Rect(0, 0, 160, 120) {
		t.Fatalf("decoded %v, %v", img.Bounds(), err)
	}
}

func TestCameraView_Snapshot(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[0].DeviceID)
	f.frame, f.status = testPicture(320, 180, color.RGBA{0, 180, 170, 255}), video.Status{State: video.Playing}
	u.OpenCamera(a.cams[0].DeviceID)
	u.snapshot()
	u.Drain()
	files, _ := filepath.Glob(filepath.Join(u.d.SnapshotDir, "padest-*.png"))
	if len(files) != 1 || !u.snap.on || u.snap.path != files[0] { // stage 7c: a card, not a toast
		t.Fatalf("files %v card %v %q", files, u.snap.on, u.snap.path)
	}
}

func TestSnapshot_OnlyWhenPlaying(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[0].DeviceID)
	f.frame, f.status = testPicture(320, 180, color.RGBA{0, 180, 170, 255}), video.Status{State: video.Connecting}
	u.OpenCamera(a.cams[0].DeviceID)
	u.snapshot()
	u.Drain()
	files, _ := filepath.Glob(filepath.Join(u.d.SnapshotDir, "*.png"))
	if len(files) != 0 || u.toast != "Wait for the live picture" {
		t.Fatalf("files %v toast %q", files, u.toast)
	}
}

func TestSaveSnapshot_NoOverwrite(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 25, 18, 30, 5, 0, time.Local)
	img := testPicture(32, 18, color.RGBA{1, 2, 3, 255})
	p1, err1 := saveSnapshot(dir, "padest", img, at)
	p2, err2 := saveSnapshot(dir, "padest", img, at)
	if err1 != nil || err2 != nil || p2 != filepath.Join(dir, "padest-20261225-183005-2.png") {
		t.Fatalf("second path %s (%v, %v)", p2, err1, err2)
	}
	for _, p := range []string{p1, p2} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPicturesDir(t *testing.T) {
	files := map[string]string{"/home/me/.config/user-dirs.dirs": "# xdg\nXDG_DESKTOP_DIR=\"$HOME/Desktop\"\nXDG_PICTURES_DIR=\"$HOME/Bilder\"\n"}
	read := func(p string) ([]byte, error) {
		if s, ok := files[p]; ok {
			return []byte(s), nil
		}
		return nil, os.ErrNotExist
	}
	noEnv := func(string) string { return "" }
	if got := picturesDir("linux", "/home/me", read, noEnv); got != "/home/me/Bilder/Tapo" {
		t.Fatalf("linux with user-dirs: %s", got)
	}
	none := func(string) ([]byte, error) { return nil, os.ErrNotExist }
	if got := picturesDir("linux", "/home/me", none, noEnv); got != "/home/me/Pictures/Tapo" {
		t.Fatalf("linux without: %s", got)
	}
	if got := picturesDir("windows", `C:\Users\me`, none, noEnv); got != `C:\Users\me\Pictures\Tapo` {
		t.Fatalf("windows: %s", got)
	}
	if got := picturesDir("darwin", "/Users/me", none, noEnv); got != "/Users/me/Pictures/Tapo" {
		t.Fatalf("mac: %s", got)
	}
}

func TestCameraView_Fullscreen(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	var calls []bool
	u.d.Fullscreen = func(on bool) { calls = append(calls, on) }
	u.OpenCamera(a.cams[0].DeviceID)
	u.setFullscreen(true)
	u.setFullscreen(false)
	u.setFullscreen(true)
	u.escape() // leaves fullscreen first…
	if u.Screen() != ScreenCamera {
		t.Fatalf("Esc in fullscreen changed the screen to %v", u.Screen())
	}
	u.escape() // …then goes back
	if u.Screen() != ScreenCameras || len(calls) != 4 || calls[0] != true || calls[1] != false || calls[3] != false {
		t.Fatalf("screen %v calls %v", u.Screen(), calls)
	}
}

func TestScreens_Cameras(t *testing.T) {
	u, a, feeds := signedInUI(t, 10)
	tints := []color.RGBA{{220, 120, 60, 255}, {60, 160, 220, 255}, {120, 200, 90, 255}, {200, 80, 160, 255}}
	for i, c := range a.cams {
		if i%3 != 2 { // some cameras have no thumbnail yet
			feeds.feed(c.DeviceID).thumb = testPicture(320, 180, tints[i%len(tints)])
		}
	}
	for _, w := range []int{400, 800, 1280, 1920} {
		shoot(t, u, w, 800, "cameras-"+itoa(w))
	}
}

func TestScreens_Camera(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	id := a.cams[0].DeviceID
	f := feeds.feed(id)
	u.OpenCamera(id)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	shoot(t, u, 1280, 800, "camera-playing-1280")
	shoot(t, u, 400, 700, "camera-playing-400")
	f.frame, f.status = nil, video.Status{State: video.Connecting}
	shoot(t, u, 1280, 800, "camera-connecting")
	f.status = video.Status{State: video.Failed, Err: errOffline, RetryAt: time.Now().Add(8 * time.Second)}
	shoot(t, u, 1280, 800, "camera-failed")
	shoot(t, u, 400, 700, "camera-failed-400")
}
