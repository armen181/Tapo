package gui

import (
	"fmt"
	"image"
	"testing"
)

// TestLayout_EverySizeAndScale draws every screen at the size-class edges
// and at 100 % and 150 % text: nothing panics, and the navigation stays
// reachable with targets of at least 32 dp inside the window.
func TestLayout_EverySizeAndScale(t *testing.T) { // TestMatrix_BothAppearances
	sizes := []image.Point{{360, 480}, {599, 700}, {600, 700}, {839, 700}, {840, 800}, {1199, 800}, {1200, 800}, {1599, 900}, {1600, 900}, {2560, 1440}}
	for _, look := range []string{"dark", "light"} {
		for _, scale := range []float64{1, 1.5} {
			for _, sz := range sizes {
				t.Run(fmt.Sprintf("%s/%v@%dx%d", look, scale, sz.X, sz.Y), func(t *testing.T) {
					restoreColours(t)
					u, a, _ := eventsUI(t, 20)
					u.d.Settings.TextScale = scale
					u.d.Settings.Appearance = look
					shows := []func(){u.ShowCameras, u.ShowGrid, u.ShowEvents, u.ShowSettings, func() { u.OpenCamera(a.cams[0].DeviceID) },
						// Stage 7c: the switcher, a filtered empty list, a zoomed camera.
						func() { u.ShowCameras(); u.openSwitcher() },
						func() { u.ShowEvents(); u.setEventKind(1); u.setEventFilter("varot_durs-id") },
						func() { u.OpenCamera(a.cams[0].DeviceID); u.zoomBy(3, u.zoomCentre()) },
					}
					for _, show := range shows {
						show()
						u.Drain()
						var x routed
						x.frame(u, sz.X, sz.Y) // must not panic
						x.frame(u, sz.X, sz.Y)
						if u.switcher.open { // the switcher fits the window
							if !u.switcher.rect.In(image.Rect(0, 0, sz.X, sz.Y)) {
								t.Errorf("switcher %v outside the window", u.switcher.rect)
							}
							u.closeSwitcher()
							continue
						}
						if u.prefs.open { // Preferences: the panel fits the window
							if !u.prefs.rect.In(image.Rect(0, 0, sz.X, sz.Y)) {
								t.Errorf("Preferences %v outside the window", u.prefs.rect)
							}
							u.closePrefs()
							continue
						}
						if u.Screen() == ScreenCamera { // a detail screen: Back and its own controls
							win := image.Rect(0, 0, sz.X, sz.Y)
							for _, l := range []string{"Back", "Snapshot (S)", "Fullscreen (F)"} {
								if b, ok := boundsOf(&x, l); !ok || b.Dx() < 32 || b.Dy() < 32 || !b.In(win) {
									t.Errorf("camera view: %q at %v (want ≥ 32 dp, inside the window)", l, b)
								}
							}
							continue
						}
						if u.sidebarDocked() {
							if len(u.navRects) != 2 {
								t.Errorf("screen %v: %d navigation targets in the sidebar", u.Screen(), len(u.navRects))
							}
						} else if b, ok := boundsOf(&x, "Show the sidebar"); !ok || b.Dx() < 32 || b.Dy() < 32 {
							t.Errorf("screen %v: no sidebar button (%v) with the sidebar hidden", u.Screen(), b)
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
}
