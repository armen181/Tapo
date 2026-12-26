package gui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func TestShadowImage_SoftEdge(t *testing.T) {
	r, blur := 8, 12
	img := shadowImage(r, blur, 0.3)
	n := 2*blur + 2*r + 1
	if b := img.Bounds(); b.Dx() != n || b.Dy() != n {
		t.Fatalf("size %v, want %d²", b, n)
	}
	mid := n / 2
	peak := img.NRGBAAt(mid, mid).A
	if peak == 0 {
		t.Fatal("no shadow at the centre")
	}
	for x := mid; x < n-1; x++ {
		if a, b := img.NRGBAAt(x, mid).A, img.NRGBAAt(x+1, mid).A; b > a {
			t.Fatalf("alpha rises outward at x=%d: %d → %d", x, a, b)
		}
	}
	if out := img.NRGBAAt(n-1, mid).A; float64(out) > 0.05*float64(peak) {
		t.Fatalf("outer pixel %d vs peak %d", out, peak)
	}
}

func TestShadow_CacheKeyedByAlpha(t *testing.T) {
	restoreColours(t)
	u, _ := newTestUI(t, newFakeAccount(1))
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Now: time.Now()}
	u.shadow(gtx, image.Pt(100, 60), 12, shadowSpec{Y: 4, Blur: 12, Alpha: 0.2})
	u.shadow(gtx, image.Pt(100, 60), 12, shadowSpec{Y: 4, Blur: 12, Alpha: 0.3})
	u.shadow(gtx, image.Pt(300, 90), 12, shadowSpec{Y: 4, Blur: 12, Alpha: 0.3}) // same slices, other size
	if len(u.shadows) != 2 {
		t.Fatalf("%d cached shadows, want 2", len(u.shadows))
	}
	setColours(darkPalette, accents[0].Base)
	dark := u.shadowMd().Alpha
	setColours(lightPalette, accents[0].Base)
	if light := u.shadowMd().Alpha; light >= dark {
		t.Fatalf("light shadow alpha %v not below dark %v", light, dark)
	}
}

func TestBlurDown_SmallAndSmooth(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y++ {
		for x := 640; x < 1280; x++ {
			src.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
		}
	}
	for y := 0; y < 720; y++ {
		for x := 0; x < 640; x++ {
			src.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
		}
	}
	out := blurDown(src)
	if b := out.Bounds(); b.Dx() != 80 || b.Dy() != 45 {
		t.Fatalf("size %v, want 80×45", b)
	}
	y := 22
	for x := 0; x < 79; x++ {
		a, b := out.RGBAAt(x, y).R, out.RGBAAt(x+1, y).R
		if d := int(b) - int(a); d > 64 || d < -64 {
			t.Fatalf("step %d between x=%d and %d", d, x, x+1)
		}
	}
	if out.RGBAAt(0, y).R > 10 || out.RGBAAt(79, y).R < 245 {
		t.Fatal("blur reached the far edges")
	}
}

func TestBackdrop_RateLimited(t *testing.T) {
	a := image.NewRGBA(image.Rect(0, 0, 64, 36))
	b := image.NewRGBA(image.Rect(0, 0, 64, 36))
	t0 := time.Now()
	var bd backdrop
	bd.update(a, t0)
	bd.update(b, t0.Add(100*time.Millisecond))
	if bd.builds != 1 {
		t.Fatalf("builds after 100 ms = %d, want 1", bd.builds)
	}
	bd.update(b, t0.Add(300*time.Millisecond))
	if bd.builds != 2 {
		t.Fatalf("builds after 300 ms = %d, want 2", bd.builds)
	}
	if _, ok := bd.op(); !ok {
		t.Fatal("no backdrop image")
	}
}

func renderAt(t *testing.T, w, h int, draw func(gtx layout.Context)) *image.RGBA {
	t.Helper()
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Exact(image.Pt(w, h)), Now: time.Now()}
	draw(gtx)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	return img
}

func TestGlass_SolidWithReduceTransparency(t *testing.T) {
	restoreColours(t)
	u, _ := newTestUI(t, newFakeAccount(1))
	bg, base := rgb(0x000000), rgb(0xC8C8C8)
	draw := func(gtx layout.Context) {
		paint.Fill(gtx.Ops, bg)
		u.glass(gtx, image.Pt(100, 100), 16, base)
	}
	u.d.Settings.ReduceTransparency = true
	img := renderAt(t, 100, 100, draw)
	if c := img.RGBAAt(50, 50); c.R < 198 || c.R > 202 {
		t.Fatalf("solid glass centre = %v, want %v", c, base)
	}
	u.d.Settings.ReduceTransparency = false
	img = renderAt(t, 100, 100, draw)
	if c := img.RGBAAt(50, 50); c.R < 184 || c.R > 196 { // 92 % of 200 over black, blended in linear light
		t.Fatalf("glass centre = %v, want a 92 %% blend", c)
	}
}

func TestActivity_StillWithReduceMotion(t *testing.T) {
	c := newFrameClock()
	u, _ := newTestUI(t, newFakeAccount(1))
	if _, pending := c.step(func(gtx layout.Context) { u.activity(gtx, 32, colText) }); pending {
		t.Fatal("still activity indicator asked for a frame")
	}
}

func TestActivity_LoopsAt66ms(t *testing.T) {
	c := newFrameClock()
	u, _ := newTestUI(t, newFakeAccount(1))
	u.d.Settings.ReduceMotion = false
	at, pending := c.step(func(gtx layout.Context) { u.activity(gtx, 32, colText) })
	if !pending || at.Sub(c.now) < 60*time.Millisecond {
		t.Fatalf("activity asked for a frame %v ahead (pending %v)", at.Sub(c.now), pending)
	}
}

func TestShimmer_StillWithReduceMotion(t *testing.T) {
	c := newFrameClock()
	u, _ := newTestUI(t, newFakeAccount(1))
	if _, pending := c.step(func(gtx layout.Context) { u.shimmer(gtx, image.Pt(160, 90), 12) }); pending {
		t.Fatal("still shimmer asked for a frame")
	}
	u.d.Settings.ReduceMotion = false
	if _, pending := c.step(func(gtx layout.Context) { u.shimmer(gtx, image.Pt(160, 90), 12) }); !pending {
		t.Fatal("shimmer did not loop")
	}
}
