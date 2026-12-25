package gui

import (
	"fmt"
	"image"
	"testing"
)

// TestLayout_EverySizeAndScale draws every screen at the size-class edges
// and at 100 % and 150 % text: nothing panics, and the navigation stays
// reachable with targets of at least 32 dp inside the window.
func TestLayout_EverySizeAndScale(t *testing.T) {
	sizes := []image.Point{{360, 480}, {599, 700}, {600, 700}, {839, 700}, {840, 800}, {1199, 800}, {1200, 800}, {1599, 900}, {1600, 900}, {2560, 1440}}
	for _, scale := range []float64{1, 1.5} {
		for _, sz := range sizes {
			t.Run(fmt.Sprintf("%v@%dx%d", scale, sz.X, sz.Y), func(t *testing.T) {
				u, a, _ := eventsUI(t, 20)
				u.d.Settings.TextScale = scale
				shows := []func(){u.ShowCameras, u.ShowGrid, u.ShowEvents, u.ShowSettings, func() { u.OpenCamera(a.cams[0].DeviceID) }}
				for _, show := range shows {
					show()
					u.Drain()
					frame(u, sz.X, sz.Y) // must not panic
					frame(u, sz.X, sz.Y)
					if u.Screen() == ScreenCamera && sz.X < 600 {
						continue // a detail screen on compact: a back button instead
					}
					if len(u.navRects) != 3 {
						t.Errorf("screen %v: %d navigation targets", u.Screen(), len(u.navRects))
					}
					for _, r := range u.navRects {
						if r.Dx() < 32 || r.Dy() < 32 || !r.In(image.Rect(0, 0, sz.X, sz.Y)) {
							t.Errorf("screen %v: navigation target %v", u.Screen(), r)
						}
					}
				}
			})
		}
	}
}
