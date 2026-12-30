package gui

import (
	"errors"
	"image"
	"testing"
	"time"

	"gioui.org/layout"
)

// emptyEventsPanel is a camera view with the inspector's Events tab open
// and no events.
func emptyEventsPanel(t *testing.T, w, h int) (*UI, *routed) {
	t.Helper()
	u, a, _ := eventsUI(t, 0)
	x := &routed{}
	x.advance(0)
	u.OpenCamera(a.cams[0].DeviceID)
	u.cam.panelInit, u.cam.panelOpen, u.cam.panelTab = true, true, tabEvents
	for i := 0; i < 3; i++ {
		steps(u, x, w, h, 500*time.Millisecond)
		u.Drain()
	}
	if len(u.cam.ev.items) != 0 || u.cam.ev.loading {
		t.Fatalf("%d events, loading %v: want an empty tab", len(u.cam.ev.items), u.cam.ev.loading)
	}
	return u, x
}

// The inspector's "No events" sits in the middle of the tab (it stuck to
// the panel's left edge).
func TestFix11_NoEventsIsCentred(t *testing.T) {
	u, _ := emptyEventsPanel(t, 1280, 800)
	const w, h = 320, 640
	var bg image.Point // a corner: never part of the message
	img := renderAt(t, w, h, func(gtx layout.Context) {
		fill(gtx, colSurface)
		gtx.Constraints.Min = image.Point{} // as the inspector lays its tabs out
		u.layoutCamEventsTab(gtx)
	})
	var ink image.Rectangle
	for y := 0; y < h; y++ {
		for px := 0; px < w; px++ {
			if img.RGBAAt(px, y) != img.RGBAAt(bg.X, bg.Y) {
				ink = ink.Union(image.Rect(px, y, px+1, y+1))
			}
		}
	}
	if ink.Empty() {
		t.Fatal("nothing drawn")
	}
	left, right, top, bottom := ink.Min.X, w-ink.Max.X, ink.Min.Y, h-ink.Max.Y
	if abs(left-right) > 4 || abs(top-bottom) > 24 { // the icon's own margins aren't even
		t.Fatalf("the message at %v in %dx%d: %d left, %d right, %d above, %d below; want it in the middle", ink, w, h, left, right, top, bottom)
	}
}

// "Couldn't load events" too, wherever the inspector is: beside the video,
// floating over it, or a bottom sheet.
func TestFix11_EventsErrorIsCentred(t *testing.T) {
	for _, sz := range []image.Point{{X: 1920, Y: 1000}, {X: 900, Y: 700}, {X: 500, Y: 800}} {
		u, x := emptyEventsPanel(t, sz.X, sz.Y)
		u.cam.ev.err = errors.New("no network")
		steps(u, x, sz.X, sz.Y, 100*time.Millisecond)
		btn, ok := boundsOf(x, "Try again")
		if !ok {
			t.Fatalf("%v: no Try again", sz)
		}
		// The panel spans from its tabs' left inset to the close button's right one.
		seg, ok1 := boundsOf(x, tabLabels[tabControls])
		cl, ok2 := boundsOf(x, "Close the inspector")
		if !ok1 || !ok2 {
			t.Fatalf("%v: no tabs (%v) or close button (%v)", sz, ok1, ok2)
		}
		mid, want := (btn.Min.X+btn.Max.X)/2, (seg.Min.X+cl.Max.X)/2
		if abs(mid-want) > 12 {
			t.Errorf("%v: Try again centred at %d, the panel at about %d", sz, mid, want)
		}
	}
}
