package gui

import (
	"context"
	"image"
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
// (saved keychain sign-in, real relay, real FFmpeg) and screenshots it:
// the picture refresher on the cameras screen, HD vs SD on Padest and
// mejtex, and the 3x3 grid with a resource check. TAPO_LIVE=1 enables it;
// TAPO_LIVE_HOLD=<seconds> keeps the grid playing longer.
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
	var logf func(string, ...any)
	if os.Getenv("TAPO_LIVE_LOG") == "1" {
		logf = t.Logf
	}
	only := os.Getenv("TAPO_LIVE_ONLY") // "grid": skip the refresher and HD/SD steps
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP, Logf: logf})
	defer acc.Close()
	feeds := video.NewFeeds(acc, ffmpeg, t.TempDir()) // no saved pictures yet
	defer feeds.Close()
	refresher := video.NewRefresher(func(d tapo.Device) video.RefreshFeed { return feeds.Get(d, relay.QualitySD) },
		10*time.Minute, 20*time.Second, time.Now)
	defer refresher.Stop()
	u := NewUI(Deps{Account: acc, Feeds: liveFeeds{feeds}, Settings: LoadSettings(t.TempDir() + "/s.json"),
		SnapshotDir: t.TempDir(), Refresher: refresher})
	u.Start()
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen %v (sign in with tapo-go login first)", u.Screen())
	}
	find := func(name string) tapo.Device {
		for _, d := range acc.Cameras() {
			if strings.EqualFold(d.Name(), name) {
				return d
			}
		}
		t.Fatalf("no camera named %s", name)
		return tapo.Device{}
	}

	// 1. The refresher fills in pictures while the cameras screen is shown.
	refreshFor := 90 * time.Second
	if only == "grid" {
		refreshFor = 0
	}
	for end := time.Now().Add(refreshFor); time.Now().Before(end); time.Sleep(500 * time.Millisecond) {
		frame(u, 1280, 800)
	}
	for _, d := range acc.Cameras() {
		f := feeds.Get(d, relay.QualitySD)
		a, _ := f.Availability()
		at := "no picture"
		if tt := f.ThumbTime(); !tt.IsZero() {
			at = "picture " + humanAgo(time.Since(tt))
		}
		t.Logf("refresher: %-12s %-10s availability %d", d.Name(), at, a)
	}
	shoot(t, u, 1280, 800, "live-cameras-refreshed")

	// 2. HD vs SD in the camera view.
	waitPlaying := func(name string) Feed {
		deadline := time.Now().Add(40 * time.Second)
		for u.camFeed == nil || u.camFeed.Status().State != video.Playing {
			if time.Now().After(deadline) {
				t.Fatalf("%s never played: %+v", name, u.camFeed.Status())
			}
			frame(u, 1280, 800)
			time.Sleep(200 * time.Millisecond)
		}
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
			frame(u, 1280, 800)
		}
		return u.camFeed
	}
	sizes := map[string]image.Point{}
	steps := []string{"Padest", "mejtex"}
	if only == "grid" {
		steps = nil
	}
	for i, name := range steps {
		d := find(name)
		if i == 0 {
			u.OpenCamera(d.DeviceID)
		} else {
			u.switchCamera(d.DeviceID)
		}
		for _, q := range []relay.Quality{relay.QualityHD, relay.QualitySD} {
			if u.cameraQuality(d.DeviceID) != q {
				u.toggleQuality()
			}
			f := waitPlaying(name)
			sz := f.Frame().Bounds().Size()
			sizes[name+" "+qualityLabel(q)] = sz
			t.Logf("%s %s: %dx%d at %.1f fps", name, qualityLabel(q), sz.X, sz.Y, f.FrameRate())
			if i == 0 && q == relay.QualityHD {
				u.cam.infoOpen, u.cam.lastMove = true, time.Now()
				shoot(t, u, 1280, 800, "live-camera-padest-hd")
				u.cam.infoOpen = false
			}
		}
		if hd, sd := sizes[name+" HD"], sizes[name+" SD"]; hd.X <= sd.X {
			t.Errorf("%s: HD %v is not larger than SD %v", name, hd, sd)
		}
	}
	if u.Screen() == ScreenCamera {
		u.Back()
	}

	// 3. The 3x3 grid: nine SD streams, resources stay flat.
	u.setGridLayout(9)
	u.ShowGrid()
	hold := 25 * time.Second
	if s, err := strconv.Atoi(os.Getenv("TAPO_LIVE_HOLD")); err == nil {
		hold = time.Duration(s) * time.Second
	}
	start := time.Now()
	sampled := 0
	for time.Since(start) < hold+9*1500*time.Millisecond {
		frame(u, 1280, 800)
		if el := time.Since(start); (sampled == 0 && el > hold/2+12*time.Second) || (sampled == 1 && el > hold+12*time.Second) {
			logResources(t)
			sampled++
		}
		time.Sleep(250 * time.Millisecond)
	}
	for i, f := range u.grid.feeds {
		if f != nil {
			t.Logf("grid cell %d %-12s %+v", i, u.grid.cells[i].Name(), f.Status())
		}
	}
	shoot(t, u, 1280, 800, "live-grid-9")
	u.ShowCameras()
	refresher.Stop()
	feeds.Close()
	time.Sleep(time.Second)
	if out, _ := exec.Command("pgrep", "-P", strconv.Itoa(os.Getpid()), "ffmpeg").Output(); len(strings.TrimSpace(string(out))) > 0 {
		t.Errorf("FFmpeg still running after closing: %s", out)
	}
	_ = context.Background()
}

// logResources logs CPU and memory of this process and its FFmpeg children.
func logResources(t *testing.T) {
	pid := strconv.Itoa(os.Getpid())
	self, _ := exec.Command("ps", "-o", "%cpu=,rss=", "-p", pid).Output()
	kids, _ := exec.Command("ps", "-o", "%cpu=,rss=,comm=", "--ppid", pid).Output()
	var cpu, rss float64
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(string(kids)), "\n") {
		f := strings.Fields(line)
		if len(f) == 3 && f[2] == "ffmpeg" {
			c, _ := strconv.ParseFloat(f[0], 64)
			r, _ := strconv.ParseFloat(f[1], 64)
			cpu, rss, n = cpu+c, rss+r, n+1
		}
	}
	t.Logf("resources: app %s (cpu%% rss KiB); %d ffmpeg: %.1f%% cpu, %.0f MiB", strings.TrimSpace(string(self)), n, cpu, rss/1024)
}
