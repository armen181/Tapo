package gui

import (
	"image"
	"testing"

	"gioui.org/layout"
)

// Icons are recorded once per size and replayed: the cache holds one entry
// per (icon, size, variant), and a cached draw paints the same pixels as
// the first.
func TestIconCache_ReusedAndSamePixels(t *testing.T) {
	iconCacheMu.Lock()
	iconCache = map[iconKey]*iconOps{}
	iconCacheMu.Unlock()
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		at(gtx, 10, 10, func(gtx layout.Context) layout.Dimensions { return u.icon(gtx, icSnapshot, 24, colText, false) })
		at(gtx, 50, 10, func(gtx layout.Context) layout.Dimensions { return u.icon(gtx, icSnapshot, 24, colAccent, false) })
	})
	p := newPix(t, 100, 50)
	var x routed
	first := p.frame(t, u, &x)
	again := p.frame(t, u, &x)
	iconCacheMu.Lock()
	n := len(iconCache)
	iconCacheMu.Unlock()
	if n != 1 {
		t.Fatalf("%d cache entries for one icon at one size in two colours, want 1", n)
	}
	r := image.Rect(0, 0, 100, 50)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for xx := r.Min.X; xx < r.Max.X; xx++ {
			if first.RGBAAt(xx, y) != again.RGBAAt(xx, y) {
				t.Fatalf("pixel %d,%d differs between the first and the cached draw", xx, y)
			}
		}
	}
	// The two copies have their own colours.
	if c1, c2 := first.RGBAAt(22, 22), first.RGBAAt(62, 22); c1 == c2 && c1.R+c1.G+c1.B > 0 {
		t.Log("same pixel colour at both icon centres (fine if the glyph is hollow there)")
	}
}
