package gui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

func TestIcons_AllInsideGrid(t *testing.T) {
	for _, ic := range allIcons {
		for _, filled := range []bool{false, true} {
			p := ic.pen(filled)
			if !p.any {
				t.Errorf("%s: draws nothing", ic.Name)
				continue
			}
			if p.min.X < 1-1e-3 || p.min.Y < 1-1e-3 || p.max.X > 23+1e-3 || p.max.Y > 23+1e-3 {
				t.Errorf("%s (filled %v): reaches %v–%v, outside [1, 23]", ic.Name, filled, p.min, p.max)
			}
		}
	}
}

func painted(img *image.RGBA) int {
	n := 0
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i-3] < 128 { // black ink on white
			n++
		}
	}
	return n
}

func renderIcon(t *testing.T, ic *Icon, filled bool) *image.RGBA {
	t.Helper()
	u, _ := newTestUI(t, newFakeAccount(1))
	return renderAt(t, 24, 24, func(gtx layout.Context) {
		paint.Fill(gtx.Ops, rgb(0xFFFFFF))
		u.icon(gtx, ic, 24, rgb(0x000000), filled)
	})
}

func TestIcons_DrawSomething(t *testing.T) {
	for _, ic := range allIcons {
		if n := painted(renderIcon(t, ic, false)); n < 8 {
			t.Errorf("%s: %d pixels painted", ic.Name, n)
		}
	}
}

func TestIcons_FilledDiffers(t *testing.T) {
	for _, ic := range []*Icon{icBell, icCamera, icPerson, icSettings, icLive} {
		line, fill := painted(renderIcon(t, ic, false)), painted(renderIcon(t, ic, true))
		if fill <= line {
			t.Errorf("%s: filled %d pixels, line %d", ic.Name, fill, line)
		}
	}
}

func TestIcons_UniqueNames(t *testing.T) {
	seen := map[string]bool{}
	for _, ic := range allIcons {
		if seen[ic.Name] {
			t.Errorf("duplicate icon %q", ic.Name)
		}
		seen[ic.Name] = true
	}
}

// TestShot_Icons writes a contact sheet of every icon at 16, 20 and 24 dp in
// both appearances, line and filled, for a person to look at.
func TestShot_Icons(t *testing.T) {
	if os.Getenv("TAPO_SCREENSHOTS") != "1" {
		t.Skip("set TAPO_SCREENSHOTS=1 to render screenshots")
	}
	restoreColours(t)
	u, _ := newTestUI(t, newFakeAccount(1))
	cols := 13
	cell := 40
	rows := (len(allIcons) + cols - 1) / cols
	w, h := cols*cell, rows*cell*4+8
	for _, p := range []Palette{darkPalette, lightPalette} {
		setColours(p, accents[0].Base)
		img := renderAt(t, w, h, func(gtx layout.Context) {
			paint.Fill(gtx.Ops, colBg)
			for band, sz := range []struct {
				dp     float32
				filled bool
			}{{16, false}, {20, false}, {24, false}, {24, true}} {
				for i, ic := range allIcons {
					x := (i%cols)*cell + (cell-int(sz.dp))/2
					y := band*rows*cell + (i/cols)*cell + (cell-int(sz.dp))/2
					st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
					u.icon(gtx, ic, unit.Dp(sz.dp), colText, sz.filled)
					st.Pop()
				}
			}
		})
		name := "icons-dark.png"
		if !p.Dark {
			name = "icons-light.png"
		}
		dir := filepath.Join("testdata", "screens")
		os.MkdirAll(dir, 0o755)
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, img)
		f.Close()
	}
}
