package gui

import (
	"context"
	"image"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/audio"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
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
		SnapshotDir: t.TempDir(), Refresher: refresher,
		Events: func() Events {
			if e := acc.Events(); e != nil {
				return e
			}
			return nil
		}})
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
				u.cam.panelInit, u.cam.panelOpen, u.cam.panelTab, u.cam.lastMove = true, true, tabInfo, time.Now()
				shoot(t, u, 1280, 800, "live-camera-padest-hd")
				u.cam.panelOpen = false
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
	// Events side by side (pictures only: no clip player in this run).
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	u.Drain()
	if len(u.evs.items) > 0 {
		u.selectEvent(u.evs.items[0])
		for i := 0; i < 20; i++ { // the visible pictures download
			frame(u, 1280, 800)
			u.Drain()
			time.Sleep(100 * time.Millisecond)
		}
		t.Logf("events: %d listed, first %s at %s", len(u.evs.items), u.evs.items[0].Camera, u.evs.items[0].Time.Format("15:04"))
		shoot(t, u, 1280, 800, "live-events-split")
	}
	u.ShowCameras()
	u.Drain()
	frame(u, 1280, 860)
	u.Drain()
	shoot(t, u, 1280, 860, "live-cameras-stage7")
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

type recordOut struct {
	mu sync.Mutex
	s  *audio.Stream
}

func (o *recordOut) Play(s *audio.Stream) error { o.mu.Lock(); o.s = s; o.mu.Unlock(); return nil }
func (o *recordOut) Stop()                      {}
func (o *recordOut) SetVolume(float64)          {}

// TestLive_ControlsAndListen reads camera status and positions and listens
// to Padest for 5 s, all read-only (TAPO_LIVE=1).
func TestLive_ControlsAndListen(t *testing.T) {
	if os.Getenv("TAPO_LIVE") != "1" {
		t.Skip("set TAPO_LIVE=1 to run against your real cameras")
	}
	client := tapo.NewClient()
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP})
	defer acc.Close()
	if err := acc.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctl := acc.Controls()
	find := func(name string) tapo.Device {
		for _, d := range acc.Cameras() {
			if strings.EqualFold(d.Name(), name) {
				return d
			}
		}
		t.Fatalf("no camera %s", name)
		return tapo.Device{}
	}
	ctx := context.Background()
	for _, name := range []string{"Padest", "mejtex"} {
		st, err := ctl.Status(ctx, find(name))
		if err != nil {
			t.Fatalf("%s status: %v", name, err)
		}
		t.Logf("%s: LED %v privacy %v motion %v/%s night %q wifi %s %d dBm sd %s known %v",
			name, st.LED, st.Privacy, st.Motion, st.Sensitivity, st.Night, st.WiFiSSID, st.WiFiDBm, st.SD, st.Known)
	}
	presets, ptz, err := ctl.PTZ(ctx, find("mejtex"))
	t.Logf("mejtex pan/tilt %v presets %v err %v", ptz, presets, err)
	if _, ptz, _ := ctl.PTZ(ctx, find("Padest")); ptz {
		t.Error("Padest (C100) reported a motor")
	}
	out := &recordOut{}
	l := audio.NewListener(acc.HubAt, out)
	if err := l.Start(find("Padest"), relay.QualitySD); err != nil {
		t.Fatal(err)
	}
	defer l.Stop()
	time.Sleep(12 * time.Second) // the stream needs ~6 s to start
	out.mu.Lock()
	s := out.s
	out.mu.Unlock()
	buffered := s.Buffered()
	pcm := make([]byte, 16000) // 0.5 s
	s.Read(pcm)
	peak := 0
	for i := 0; i+1 < len(pcm); i += 2 {
		v := int(int16(uint16(pcm[i]) | uint16(pcm[i+1])<<8))
		if v < 0 {
			v = -v
		}
		peak = max(peak, v)
	}
	t.Logf("Padest audio: buffered %v, peak %d of 32767", buffered, peak)
	if buffered == 0 {
		t.Fatal("no audio arrived")
	}
	if peak >= 32000 {
		t.Error("audio at full scale: probably header bytes decoded as samples (clicks)")
	}
}

// TestLive_ControlChanges changes real cameras and puts them back: Padest's
// LED off and on again, mejtex one step right and back left. It runs only
// with TAPO_LIVE_CHANGE=1, after the user agreed.
func TestLive_ControlChanges(t *testing.T) {
	if os.Getenv("TAPO_LIVE_CHANGE") != "1" {
		t.Skip("changes real cameras: set TAPO_LIVE_CHANGE=1 (with the owner's OK)")
	}
	client := tapo.NewClient()
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP})
	defer acc.Close()
	if err := acc.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctl := acc.Controls()
	var padest, mejtex tapo.Device
	for _, d := range acc.Cameras() {
		switch strings.ToLower(d.Name()) {
		case "padest":
			padest = d
		case "mejtex":
			mejtex = d
		}
	}
	ctx := context.Background()
	before, err := ctl.Status(ctx, padest)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("Padest LED before: %v", before.LED)
	if err := ctl.SetLED(ctx, padest, !before.LED); err != nil {
		t.Fatalf("SetLED: %v", err)
	}
	mid, _ := ctl.Status(ctx, padest)
	t.Logf("Padest LED after switching: %v", mid.LED)
	if err := ctl.SetLED(ctx, padest, before.LED); err != nil {
		t.Fatalf("SetLED back: %v", err)
	}
	after, _ := ctl.Status(ctx, padest)
	t.Logf("Padest LED restored: %v", after.LED)
	if mid.LED == before.LED || after.LED != before.LED {
		t.Errorf("LED %v → %v → %v: the change didn't take or wasn't undone", before.LED, mid.LED, after.LED)
	}
	if err := ctl.Move(ctx, mejtex, 10, 0); err != nil {
		t.Fatalf("Move right: %v", err)
	}
	time.Sleep(3 * time.Second)
	if err := ctl.Move(ctx, mejtex, -10, 0); err != nil {
		t.Fatalf("Move left: %v", err)
	}
	time.Sleep(3 * time.Second)
	if err := ctl.StopMove(ctx, mejtex); err != nil {
		t.Logf("StopMove: %v", err)
	}
	t.Log("mejtex moved right one step and back left")
}

// TestLive_Events lists events, decrypts a snapshot, plays 3 s of a clip
// and runs a poller baseline — all read-only (TAPO_LIVE=1).
func TestLive_Events(t *testing.T) {
	if os.Getenv("TAPO_LIVE") != "1" {
		t.Skip("set TAPO_LIVE=1 to run against your real cameras")
	}
	ffmpeg, err := video.FindFFmpeg(runtime.GOOS, "", exec.LookPath, func(p string) bool { _, err := os.Stat(p); return err == nil }, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	client := tapo.NewClient()
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP})
	defer acc.Close()
	if err := acc.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	ev := acc.Events()
	ctx := context.Background()
	all, next, err := ev.List(ctx, nil, time.Time{}, 20)
	if err != nil {
		t.Fatalf("events: %v", err)
	}
	kinds := map[string]int{}
	clips := 0
	for _, e := range all {
		kinds[tapo.KindLabel(e.Kinds)]++
		if e.Clip != nil {
			clips++
		}
	}
	t.Logf("all cameras: %d events (next page before %v), kinds %v, with clips %d", len(all), next.Format(time.RFC3339), kinds, clips)
	for _, d := range acc.Cameras() {
		if n := strings.ToLower(d.Name()); n == "padest" || n == "mejtex" {
			evs, _, err := ev.List(ctx, []string{d.DeviceID}, time.Time{}, 10)
			t.Logf("%s: %d events, err %v", d.Name(), len(evs), err)
		}
	}
	if len(all) == 0 {
		t.Skip("no events in the last 7 days")
	}
	img, err := ev.Snapshot(ctx, all[0])
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	t.Logf("snapshot of %s %s: %v", all[0].Camera, all[0].Time.Format("15:04"), img.Bounds().Size())
	for _, e := range all {
		if e.Clip == nil {
			continue
		}
		u, err := tapo.ClipURL(e.Clip, acc.Keeper().Session())
		if err != nil {
			t.Fatalf("clip address: %v", err)
		}
		c := video.NewClip(ffmpeg, u, e.Clip.Duration, nil)
		c.Play()
		deadline := time.Now().Add(20 * time.Second)
		for c.State() != video.ClipPlaying && c.State() != video.ClipFailed && time.Now().Before(deadline) {
			time.Sleep(100 * time.Millisecond)
		}
		time.Sleep(3 * time.Second)
		pos, st, frame := c.Position(), c.State(), c.Frame()
		c.Close()
		size := image.Point{}
		if frame != nil {
			size = frame.Bounds().Size()
		}
		t.Logf("clip of %s (%v): state %v position %v frame %v err %v", e.Camera, e.Clip.Duration, st, pos, size, c.Err())
		if frame == nil || pos < time.Second {
			t.Errorf("the clip didn't play")
		}
		break
	}
	calls := 0
	p := ev.Poller(time.Second, func(evs []tapo.Event) { calls++ })
	p.Start()
	time.Sleep(2500 * time.Millisecond)
	p.Stop()
	t.Logf("poller: %d alert batches in 2.5 s (baseline only, unless something just moved)", calls)
}
