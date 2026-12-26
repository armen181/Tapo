package gui

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/armen181/Tapo/internal/camctl"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// The README's screenshots: the real UI with made-up cameras, events and
// pictures, so nothing private is published. Regenerate with
// `make screenshots` (TAPO_README_SHOTS=1) after the UI changes.

const shotScale = 2 // pixels per dp: sharp on high-density screens

var demoNow = time.Date(2026, 12, 26, 14, 20, 0, 0, time.Local)

type demoCam struct {
	name, model string
	scene       scene
	infrared    bool // a dark room: the camera sees in infrared by day too
	offline     bool
}

var demoCams = []demoCam{
	{"Front door", "C120", sceneFrontDoor, false, false},
	{"Driveway", "C320WS", sceneDriveway, false, false},
	{"Garden", "C510W", sceneGarden, false, false},
	{"Living room", "C200", sceneLivingRoom, false, false},
	{"Garage", "C100", sceneGarage, true, false},
	{"Back yard", "C320WS", sceneBackYard, false, true},
}

func demoID(c demoCam) string { return "demo-" + c.model + "-" + c.name }

// demoEvents serves made-up events and their pictures.
type demoEvents struct {
	events []tapo.Event
	mu     sync.Mutex
	pics   map[string]image.Image // by event ID
}

func (d *demoEvents) List(_ context.Context, cams []string, before time.Time, n int) ([]tapo.Event, time.Time, error) {
	var out []tapo.Event
	for _, e := range d.events {
		if (before.IsZero() || e.Time.Before(before)) && (len(cams) == 0 || cams[0] == e.DeviceID) && len(out) < n {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, time.Time{}, nil
	}
	return out, out[len(out)-1].Time, nil
}

func (d *demoEvents) Snapshot(_ context.Context, e tapo.Event) (image.Image, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.pics[e.ID], nil
}

func isNight(t time.Time) bool { return t.Hour() < 8 || t.Hour() >= 17 } // December

// demoWorld is a signed-in UI with the made-up cameras.
type demoWorld struct {
	u     *UI
	a     *fakeAccount
	feeds *fakeFeeds
	now   time.Time
	pics  map[[3]int]*image.RGBA // scene, person, night → 1280×720
}

// pic draws (once) a camera's picture, with or without someone in it.
func (w *demoWorld) pic(t *testing.T, c demoCam, person, night bool) *image.RGBA {
	k := [3]int{int(c.scene), b2i(person), b2i(night || c.infrared)}
	if p, ok := w.pics[k]; ok {
		return p
	}
	p := renderScene(t, c.scene, 1280, 720, person, night || c.infrared)
	w.pics[k] = p
	return p
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func newDemoWorld(t *testing.T, look string) *demoWorld {
	t.Helper()
	restoreColours(t)
	a := &fakeAccount{saved: true}
	for _, c := range demoCams {
		a.cams = append(a.cams, tapo.Device{DeviceID: demoID(c), DeviceType: "SMART.IPCAMERA", Alias: c.name, Model: c.model})
	}
	u, feeds := newTestUI(t, a)
	w := &demoWorld{u: u, a: a, feeds: feeds, now: demoNow, pics: map[[3]int]*image.RGBA{}}
	u.d.Settings.Appearance = look
	u.d.Now = func() time.Time { return w.now }

	// Events: someone at the door, a car coming home, the garden at night…
	ev := &demoEvents{pics: map[string]image.Image{}}
	order := []int{0, 1, 2, 0, 5, 1, 2, 0, 3, 1, 0, 2, 5, 0, 1, 2, 0, 1}
	for i, ci := range order {
		c := demoCams[ci]
		at := demoNow.Add(-time.Duration(11+i*83) * time.Minute)
		person := i%3 != 1
		e := tapo.Event{ID: fmt.Sprintf("demo-%d", i), DeviceID: demoID(c), Camera: c.name, Kinds: []string{"MOTION"}, Time: at}
		if person {
			e.Kinds = []string{"MOTION", "PD"}
			e.Clip = &tapo.Clip{StreamURL: "https://v.example/s.m3u8", Duration: 16 * time.Second}
		}
		ev.events = append(ev.events, e)
		ev.pics[e.ID] = w.pic(t, c, person, isNight(at))
	}
	u.d.Events = func() Events { return ev }
	u.d.NewClip = func(e tapo.Event) Clip {
		return &fakeClip{dur: 16 * time.Second, pos: 6 * time.Second, frame: ev.pics[e.ID].(*image.RGBA), state: video.ClipPlaying}
	}

	for i, c := range demoCams {
		f := feeds.feed(demoID(c))
		f.thumb, f.thumbAt = w.pic(t, c, false, false), demoNow.Add(-time.Duration(i)*40*time.Second)
		f.frame, f.status, f.avail, f.fps = w.pic(t, c, false, false), video.Status{State: video.Playing}, video.Online, 15
		if c.offline {
			f.frame, f.status = nil, video.Status{State: video.Failed, RetryAt: demoNow.Add(time.Minute)}
			f.avail, f.availAt = video.Offline, demoNow.Add(-3*time.Hour)
		}
	}
	ctl := newFakeControls()
	ctl.ptz, ctl.presets = true, []camctl.Preset{{ID: "1", Name: "Sofa"}, {ID: "2", Name: "Window"}, {ID: "3", Name: "Door"}}
	for _, c := range demoCams {
		ctl.status[demoID(c)] = camctl.Status{LED: true, Motion: true, Sensitivity: "medium", Night: "auto",
			WiFiSSID: "Home", WiFiDBm: -56, SD: "ok", SDTotal: "59.5 GB", SDFree: "41.2 GB",
			Known: map[string]bool{"led": true, "privacy": true, "motion": true, "night": true, "wifi": true, "sd": true}}
	}
	u.d.Controls = func() Controls { return ctl }
	u.Start()
	u.Drain()
	a.mu.Lock()
	a.email = "you@example.com"
	a.mu.Unlock()
	return w
}

// settle lays the UI out a few times at the shot's size, finishing
// background work in between, so the shot shows a finished screen.
func (w *demoWorld) settle(dpW, dpH int) {
	for range 3 {
		var ops op.Ops
		w.u.Layout(demoContext(&ops, dpW, dpH, nil))
		w.u.Drain()
	}
}

func demoContext(ops *op.Ops, dpW, dpH int, r *input.Router) layout.Context {
	gtx := layout.Context{Ops: ops, Metric: unit.Metric{PxPerDp: shotScale, PxPerSp: shotScale},
		Constraints: layout.Exact(image.Pt(dpW*shotScale, dpH*shotScale)), Now: time.Now()}
	if r != nil {
		gtx.Source = r.Source()
	}
	return gtx
}

// shot renders the window (dpW×dpH, drawn at shotScale) into dir/name.png.
func (w *demoWorld) shot(t *testing.T, dir, name string, dpW, dpH int) {
	t.Helper()
	w.settle(dpW, dpH)
	pxW, pxH := dpW*shotScale, dpH*shotScale
	win, err := headless.NewWindow(pxW, pxH)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	var r input.Router // a real source: widgets draw enabled, as in the app
	w.u.Layout(demoContext(&ops, dpW, dpH, &r))
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, pxW, pxH))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func TestReadmeScreenshots(t *testing.T) {
	if os.Getenv("TAPO_README_SHOTS") != "1" {
		t.Skip("set TAPO_README_SHOTS=1 (make screenshots) to render the README's screenshots")
	}
	dir := filepath.Join("..", "..", "docs", "screenshots")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, look := range []string{"dark", "light"} {
		// Live: every camera at a glance, with the latest events.
		w := newDemoWorld(t, look)
		w.u.ShowCameras()
		w.shot(t, dir, "live-"+look, 1280, 680)

		// The grid: four cameras playing at once.
		w.u.ShowGrid()
		w.u.Drain()
		w.now = demoNow.Add(10 * time.Second) // every cell has started
		w.shot(t, dir, "grid-"+look, 1280, 640)
		w.now = demoNow

		// One camera, with its controls and the inspector.
		w.u.OpenCamera(demoID(demoCams[3]))
		w.u.Drain()
		w.u.pointerMoved()
		w.u.togglePanel()
		w.shot(t, dir, "camera-"+look, 1280, 620)
		w.u.togglePanel()
		w.u.Back()

		// Events: the timeline with a clip playing.
		w.u.ShowEvents()
		w.u.Drain()
		w.settle(1280, 800)
		w.u.selectEvent(w.u.evs.items[0])
		w.shot(t, dir, "events-"+look, 1280, 800)
	}
}
