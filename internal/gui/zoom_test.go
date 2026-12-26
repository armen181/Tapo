package gui

import (
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
)

func near32(a, b, d float32) bool { return float32(math.Abs(float64(a-b))) <= d }

func TestZoomRect_KeepsPointUnderCursor(t *testing.T) {
	pic := image.Rect(0, 0, 1600, 900)
	p := f32.Pt(400, 225) // a quarter in
	l, cx, cy := zoomAt(pic, 1, 0.5, 0.5, p, 2)
	if l != 2 {
		t.Fatalf("level %v, want 2", l)
	}
	r := zoomRect(pic, l, cx, cy)
	fx := (p.X - float32(r.Min.X)) / float32(r.Dx())
	fy := (p.Y - float32(r.Min.Y)) / float32(r.Dy())
	if !near32(fx, 0.25, 0.002) || !near32(fy, 0.25, 0.002) {
		t.Fatalf("frame point under the cursor %v,%v after zooming, want 0.25,0.25", fx, fy)
	}
}

func TestZoomRect_ClampsToPicture(t *testing.T) {
	pic := image.Rect(100, 50, 1700, 950)
	l, cx, cy := zoomAt(pic, 1, 0.5, 0.5, f32.Pt(100, 50), 4)
	r := zoomRect(pic, l, cx, cy)
	if !pic.In(r) {
		t.Fatalf("zoomed frame %v doesn't cover the picture %v", r, pic)
	}
	if l != 4 {
		t.Fatalf("level %v, want 4", l)
	}
	if l2, _, _ := zoomAt(pic, 4, cx, cy, f32.Pt(500, 500), 2); l2 != 4 {
		t.Fatalf("level %v past the 4× limit", l2)
	}
	if l3, _, _ := zoomAt(pic, 1, 0.5, 0.5, f32.Pt(500, 500), 0.5); l3 != 1 {
		t.Fatalf("level %v below 1×", l3)
	}
}

func zoomView(t *testing.T) (*UI, *routed) {
	t.Helper()
	u, _, _ := playing(t, 0)
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	u.pointerMoved()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	return u, x
}

func TestZoom_WheelZooms(t *testing.T) {
	u, x := zoomView(t)
	pic := u.cam.picRect
	c := u.cam.videoRect.Min.Add(pic.Min.Add(pic.Max).Div(2))
	wheel(x, f32.Pt(float32(c.X), float32(c.Y)), -40) // one notch up
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if !near32(u.cam.zoom.tl, 1.25, 0.01) {
		t.Fatalf("level %v after a notch up, want 1.25", u.cam.zoom.tl)
	}
	if w := u.cam.zoom.dest.Dx(); w < pic.Dx()*124/100 || w > pic.Dx()*126/100 {
		t.Fatalf("frame drawn %d wide at 1.25×, picture %d", w, pic.Dx())
	}
}

func TestZoom_KeysPlusMinusZero(t *testing.T) {
	u, x := zoomView(t)
	for _, k := range []struct {
		name key.Name
		mods key.Modifiers
		want float32
	}{{"+", key.ModShift, 1.25}, {"=", 0, 1.5625}, {"-", 0, 1.25}, {"0", 0, 1}} {
		x.key(k.name, k.mods)
		x.frame(u, 1280, 800)
		if !near32(u.cam.zoom.tl, k.want, 0.001) {
			t.Fatalf("%s: level %v, want %v", k.name, u.cam.zoom.tl, k.want)
		}
	}
}

func TestZoom_DragPansNotOverlay(t *testing.T) {
	u, x := zoomView(t)
	x.key("=", 0)
	x.key("=", 0)
	x.key("=", 0) // ≈ 1.95×
	x.frame(u, 1280, 800)
	cx := u.cam.zoom.tcx
	vis := u.overlayVisible(u.d.Now())
	c := u.cam.videoRect.Min.Add(u.cam.picRect.Min.Add(u.cam.picRect.Max).Div(2))
	from := f32.Pt(float32(c.X), float32(c.Y))
	x.send(pointer.Press, from, pointer.ButtonPrimary)
	x.frame(u, 1280, 800)
	for i := 1; i <= 5; i++ {
		x.send(pointer.Move, from.Add(f32.Pt(float32(20*i), 0)), pointer.ButtonPrimary)
		x.frame(u, 1280, 800)
	}
	x.send(pointer.Release, from.Add(f32.Pt(100, 0)), 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.cam.zoom.tcx >= cx {
		t.Fatalf("centre %v → %v: dragging right shows more of the left", cx, u.cam.zoom.tcx)
	}
	if got := u.overlayVisible(u.d.Now()); got != vis {
		t.Fatalf("controls visible %v after a pan, were %v: a drag isn't a click", got, vis)
	}
}

func TestZoom_DoubleClickStillFullscreen(t *testing.T) {
	u, x := zoomView(t)
	var full []bool
	u.d.Fullscreen = func(on bool) { full = append(full, on) }
	x.key("=", 0)
	x.frame(u, 1280, 800)
	c := u.cam.videoRect.Min.Add(u.cam.picRect.Min.Add(u.cam.picRect.Max).Div(2))
	p := f32.Pt(float32(c.X), float32(c.Y))
	for i := 0; i < 2; i++ {
		x.send(pointer.Press, p, pointer.ButtonPrimary)
		x.send(pointer.Release, p, 0)
	}
	x.frame(u, 1280, 800)
	if len(full) != 1 || !full[0] {
		t.Fatalf("double-click at 1.25×: fullscreen calls %v", full)
	}
}

func TestZoom_ResetsOnSwitchAndQuality(t *testing.T) {
	u, x := zoomView(t)
	x.key("=", 0)
	x.frame(u, 1280, 800)
	x.key("]", 0)
	x.frame(u, 1280, 800)
	if u.cam.zoom.level() != 1 {
		t.Fatalf("level %v after switching camera", u.cam.zoom.tl)
	}
	x.key("=", 0)
	x.frame(u, 1280, 800)
	u.toggleQuality()
	x.frame(u, 1280, 800)
	if u.cam.zoom.level() != 1 {
		t.Fatalf("level %v after switching quality", u.cam.zoom.tl)
	}
}

func TestZoom_SnapshotFullFrame(t *testing.T) {
	u, x := zoomView(t)
	for i := 0; i < 5; i++ {
		x.key("=", 0)
	}
	x.frame(u, 1280, 800)
	u.snapshot()
	u.Drain()
	files, _ := filepath.Glob(filepath.Join(u.d.SnapshotDir, "*.png"))
	if len(files) != 1 {
		t.Fatalf("snapshots %v", files)
	}
	f, err := os.Open(files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 1280 || b.Dy() != 720 {
		t.Fatalf("snapshot %v at 3×, want the whole 1280×720 frame", b)
	}
}

func TestZoom_LocatorFades(t *testing.T) {
	u, x := zoomView(t)
	u.d.Settings.ReduceMotion = false
	x.key("=", 0)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	if u.cam.zoom.locV < 0.99 {
		t.Fatalf("locator %v after zooming, want shown", u.cam.zoom.locV)
	}
	steps(u, x, 1280, 800, 1700*time.Millisecond)
	if u.cam.zoom.locV != 0 {
		t.Fatalf("locator %v 2 s after the last change, want gone", u.cam.zoom.locV)
	}
}
