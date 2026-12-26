package gui

import (
	"context"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/appearance"
)

func TestStartup_UsesLastScheme(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 3)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	u.d.Appearance = func(ctx context.Context) appearance.Info { <-block; return appearance.Info{} }
	u.d.Settings.LastScheme = "light"
	frame(u, 800, 600)
	if curPalette.Dark {
		t.Fatal("the first frame is dark although the system was light last time")
	}
}

func TestStartup_SavesDetectedScheme(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 3)
	u.d.Appearance = func(context.Context) appearance.Info { return appearance.Info{Scheme: appearance.Light} }
	u.lookCheckedAt = time.Time{}
	frame(u, 800, 600)
	u.Drain()
	frame(u, 800, 600)
	u.Drain()
	if u.d.Settings.LastScheme != "light" {
		t.Fatalf("LastScheme %q after the system said light", u.d.Settings.LastScheme)
	}
	if s := LoadSettings(u.d.Settings.path); s.LastScheme != "light" {
		t.Fatalf("saved LastScheme %q", s.LastScheme)
	}
}

func TestDetect_CancelledOnStop(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	done, release := make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { close(release) }) // a failure mustn't leave it blocked
	u.d.Appearance = func(ctx context.Context) appearance.Info {
		select {
		case <-ctx.Done():
			close(done)
		case <-release:
		}
		return appearance.Info{}
	}
	u.lookCheckedAt = time.Time{}
	frame(u, 800, 600)
	u.Stop()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop didn't cancel the appearance detection")
	}
}

func grayGeneric(img image.Image) *image.RGBA {
	b := img.Bounds()
	out := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			l := uint8((299*r + 587*g + 114*bl) / 1000 >> 8)
			i := out.PixOffset(x-b.Min.X, y-b.Min.Y)
			out.Pix[i], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = l, l, l, uint8(a>>8)
		}
	}
	return out
}

func TestGray_FastPathsMatchAt(t *testing.T) {
	rgba := testPicture(64, 36, color.RGBA{200, 80, 40, 255})
	ycc := image.NewYCbCr(image.Rect(0, 0, 64, 36), image.YCbCrSubsampleRatio420)
	for i := range ycc.Y {
		ycc.Y[i] = uint8(i * 7)
	}
	for i := range ycc.Cb {
		ycc.Cb[i], ycc.Cr[i] = uint8(i*3), uint8(255-i*5)
	}
	for _, img := range []image.Image{rgba, ycc} {
		got, want := grayOf(img), grayGeneric(img)
		for i := range want.Pix {
			if d := int(got.Pix[i]) - int(want.Pix[i]); d < -1 || d > 1 {
				t.Fatalf("%T: pixel byte %d is %d, want %d", img, i, got.Pix[i], want.Pix[i])
			}
		}
	}
}

func TestGray_OffUIGoroutine(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	img := testPicture(640, 360, color.RGBA{200, 80, 40, 255})
	op1, gray := u.grayFor("cam", img)
	if gray {
		t.Fatal("the grey copy was made on the UI goroutine")
	}
	_ = op1
	u.Drain()
	if _, gray := u.grayFor("cam", img); !gray {
		t.Fatal("no grey copy after the background work")
	}
}
