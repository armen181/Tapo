package gui

import (
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
)

// steps advances the clock in 16 ms frames (springs step at most 64 ms).
func steps(u *UI, x *routed, w, h int, d time.Duration) {
	for t := time.Duration(0); t < d; t += 16 * time.Millisecond {
		x.advance(16 * time.Millisecond)
		x.frame(u, w, h)
	}
}

func inspectorAt900(t *testing.T) (*UI, *routed) {
	t.Helper()
	u, _, _ := playing(t, 0)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	x.frame(u, 900, 700)
	if !u.cam.panelOpen {
		u.togglePanel()
	}
	steps(u, x, 900, 700, 600*time.Millisecond)
	if u.cam.panelRect.Empty() || !u.cam.panelFloat {
		t.Fatalf("no floating inspector at 900 (rect %v float %v)", u.cam.panelRect, u.cam.panelFloat)
	}
	return u, x
}

func TestInspector_SlidesOut(t *testing.T) {
	u, x := inspectorAt900(t)
	open := u.cam.panelRect
	u.togglePanel()
	x.frame(u, 900, 700)
	steps(u, x, 900, 700, 60*time.Millisecond)
	if r := u.cam.panelRect; r.Empty() || r.Min.X <= open.Min.X {
		t.Fatalf("inspector at %v 60 ms after closing: want it still drawn, shifted right of %v", r, open)
	}
	steps(u, x, 900, 700, 300*time.Millisecond)
	if r := u.cam.panelRect; !r.Empty() {
		t.Fatalf("inspector still drawn at %v after its exit", r)
	}
}

func TestInspector_ReopenDuringSlideOut(t *testing.T) {
	u, x := inspectorAt900(t)
	open := u.cam.panelRect
	u.togglePanel()
	x.frame(u, 900, 700)
	steps(u, x, 900, 700, 60*time.Millisecond)
	u.togglePanel()
	steps(u, x, 900, 700, 400*time.Millisecond)
	if r := u.cam.panelRect; r != open {
		t.Fatalf("reopened inspector at %v, want %v", r, open)
	}
	b, ok := boundsOf(x, tabLabels[tabInfo])
	if !ok {
		t.Fatal("no Info tab")
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 900, 700)
	if u.cam.panelTab != tabInfo {
		t.Fatalf("tab %d after clicking Info on the reopened inspector", u.cam.panelTab)
	}
}

func prefsOpen(t *testing.T) (*UI, *routed) {
	t.Helper()
	u, _, _ := signedInUI(t, 10)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	x.frame(u, 1280, 800)
	u.openPrefs(prefsGeneral)
	steps(u, x, 1280, 800, 600*time.Millisecond)
	return u, x
}

func TestPrefs_FadesOnClose(t *testing.T) {
	u, x := prefsOpen(t)
	u.closePrefs()
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 60*time.Millisecond)
	if v := u.prefs.v; v <= 0 || v >= 1 {
		t.Fatalf("Preferences opacity %v 60 ms after closing, want fading", v)
	}
	steps(u, x, 1280, 800, 300*time.Millisecond)
	if !u.prefs.rect.Empty() {
		t.Fatalf("Preferences still drawn at %v after its exit", u.prefs.rect)
	}
}

func TestPrefs_ClosingPanelInert(t *testing.T) {
	u, x := prefsOpen(t)
	c := u.prefs.rect.Min.Add(u.prefs.rect.Max).Div(2) // a tile lies under the panel's centre
	u.closePrefs()
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 30*time.Millisecond)
	if u.prefs.rect.Empty() {
		t.Fatal("the panel isn't drawn while it closes")
	}
	x.click(f32.Pt(float32(c.X), float32(c.Y)))
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.prefs.open {
		t.Fatal("a click on the closing panel reopened or kept Preferences")
	}
	if u.Screen() != ScreenCamera {
		t.Fatalf("screen %v: the click on the closing panel should reach the tile under it", u.Screen())
	}
}

func TestPrefs_ReopenDuringClose(t *testing.T) {
	u, x := prefsOpen(t)
	u.closePrefs()
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 60*time.Millisecond)
	x.key(",", key.ModShortcut)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 400*time.Millisecond)
	if !u.prefs.open || u.prefs.v < 1 {
		t.Fatalf("open %v opacity %v after reopening mid-close", u.prefs.open, u.prefs.v)
	}
	b, ok := boundsOf(x, "About")
	if !ok {
		t.Fatal("no About tab")
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	if u.prefs.tab != prefsAbout {
		t.Fatalf("tab %d after clicking About", u.prefs.tab)
	}
}

func TestPrefs_HeightFitsContent(t *testing.T) {
	u, x := prefsOpen(t)
	u.prefs.tab = prefsAbout
	steps(u, x, 1280, 800, 800*time.Millisecond)
	about := u.prefs.rect.Dy()
	if about >= 600 {
		t.Fatalf("About panel %d px tall: it should fit its content", about)
	}
	u.prefs.tab = prefsAppearance
	steps(u, x, 1280, 800, 800*time.Millisecond)
	if h := u.prefs.rect.Dy(); h == about {
		t.Fatalf("Appearance panel %d px, the same as About", h)
	}
}

func TestPrefs_TabCrossFade(t *testing.T) {
	u, x := prefsOpen(t)
	b, _ := boundsOf(x, "About")
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 40*time.Millisecond)
	if v := u.prefs.tabV; v <= 0 || v >= 1 {
		t.Fatalf("new tab's opacity %v 40 ms after switching, want fading in", v)
	}
}

func TestAbout_Centred(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsAbout)
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	pr := u.prefs.rect
	// The icon: accent-ish pixels, the first ones below the tab bar.
	cx := (pr.Min.X + pr.Max.X) / 2
	iconBottom := -1
	for y := pr.Min.Y + 80; y < pr.Max.Y; y++ { // beside the white glyph in the icon
		if nearColour(img.RGBAAt(cx-20, y), colAccent, 60) {
			iconBottom = y
		} else if iconBottom > 0 {
			break
		}
	}
	if iconBottom < 0 {
		t.Fatal("no app icon on About")
	}
	// The name: text pixels in the band below the icon.
	minX, maxX := 1<<30, -1
	for y := iconBottom + 8; y < iconBottom+40; y++ {
		for xx := pr.Min.X; xx < pr.Max.X; xx++ {
			if nearColour(img.RGBAAt(xx, y), colText, 40) {
				minX, maxX = min(minX, xx), max(maxX, xx)
			}
		}
	}
	if maxX < 0 {
		t.Fatal("no name under the icon")
	}
	if mid := (minX + maxX) / 2; mid < cx-3 || mid > cx+3 {
		t.Fatalf("name centred at x %d, icon at %d", mid, cx)
	}
	// The hero card starts at least 16 dp under the tab bar's separator.
	sep := pr.Min.Y + 64
	top := -1
	for y := sep + 1; y < sep+80; y++ {
		if nearColour(img.RGBAAt(cx, y), panelGroupFill(), 2) {
			top = y
			break
		}
	}
	if top < 0 || top-sep < 16 {
		t.Fatalf("hero card top %d, separator %d: want ≥ 16 dp between", top, sep)
	}
}
