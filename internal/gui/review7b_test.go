package gui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/video"
)

// Final review fixes (stage 7b).

// I1: with the inspector floating, the controls stay clear of it.
func TestFix_FloatingInspectorLeavesControlsClear(t *testing.T) {
	for _, w := range []int{700, 800, 900, 1000} {
		u, _, _ := playing(t, 0)
		u.d.Settings.Panel = "controls"
		u.cam.panelInit = false
		var calls []bool
		u.d.Fullscreen = func(on bool) { calls = append(calls, on) }
		var x routed
		u.pointerMoved()
		x.frame(u, w, 700)
		x.frame(u, w, 700)
		if !u.cam.panelFloat {
			t.Fatalf("%d: not floating", w)
		}
		panel := image.Rect(w-8-320, 0, w, 700)
		for _, l := range []string{"Fullscreen (F)", "Cameras", "Inspector (I)", "Snapshot (S)"} {
			b, ok := boundsOf(&x, l)
			if !ok {
				t.Fatalf("%d: no %q", w, l)
			}
			if b.Overlaps(panel) {
				t.Errorf("%d: %q at %v under the floating inspector %v", w, l, b, panel)
			}
		}
		x.click(centre(t, &x, "Fullscreen (F)"))
		x.frame(u, w, 700)
		if len(calls) == 0 {
			t.Errorf("%d: a click on Fullscreen didn't arrive", w)
		}
	}
}

// I2: Esc closes the floating inspector first (also in fullscreen).
func TestFix_EscClosesFloatingInspector(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.Panel = "controls"
	u.cam.panelInit = false
	var x routed
	x.frame(u, 800, 700)
	x.key(key.NameEscape, 0)
	x.frame(u, 800, 700)
	if u.Screen() != ScreenCamera || u.cam.panelOpen {
		t.Fatalf("800 dp: Esc → screen %v, inspector open %v (want it closed, the camera kept)", u.Screen(), u.cam.panelOpen)
	}
	v, _, _ := playing(t, 0)
	var y routed
	y.frame(v, 1600, 900)
	v.setFullscreen(true)
	v.togglePanel()
	y.frame(v, 1600, 900)
	y.key(key.NameEscape, 0)
	y.frame(v, 1600, 900)
	if !v.fullscreen || v.cam.fullPanel {
		t.Fatalf("fullscreen: Esc → fullscreen %v, inspector %v (want the inspector closed first)", v.fullscreen, v.cam.fullPanel)
	}
}

// I3: a docked sidebar can be hidden with the mouse.
func TestFix_DockedSidebarHideByMouse(t *testing.T) {
	u, _, _ := playing(t, 0)
	var x routed
	u.pointerMoved()
	x.frame(u, 1280, 800)
	x.click(centre(t, &x, "Cameras"))
	x.frame(u, 1280, 800)
	u.pointerMoved()
	x.frame(u, 1280, 800)
	if !u.sidebarDocked() {
		t.Fatal("Cameras didn't dock the sidebar at 1280")
	}
	x.click(centre(t, &x, "Hide the sidebar"))
	x.frame(u, 1280, 800)
	if u.sidebarDocked() || u.d.Settings.SidebarInCamera {
		t.Fatal("the camera view's sidebar couldn't be hidden by mouse")
	}
	v, _, _ := signedInUI(t, 3)
	var y routed
	y.frame(v, 1280, 800)
	y.click(centre(t, &y, "Hide the sidebar"))
	y.frame(v, 1280, 800)
	if !v.d.Settings.HideSidebar {
		t.Fatal("Live's docked sidebar couldn't be hidden by mouse")
	}
}

// I4: the Live toolbar stays put while the tiles scroll.
func TestFix_LiveToolbarPinned(t *testing.T) {
	u, _, _ := signedInUI(t, 12)
	var x routed
	x.frame(u, 900, 600)
	u.camList.Position.First, u.camList.Position.Offset = 3, 0
	x.frame(u, 900, 600)
	x.frame(u, 900, 600)
	b, ok := boundsOf(&x, "Show the sidebar")
	if !ok || b.Min.Y < 0 {
		t.Fatalf("after scrolling the tiles the sidebar button is at %v (%v)", b, ok)
	}
}

// I5: a tile says Online only when the camera has shown it is.
func TestFix_TileOnlineNeedsEvidence(t *testing.T) {
	u, a, feeds := signedInUI(t, 2)
	u.recordTexts = true
	frame(u, 1280, 800)
	if slices.Contains(u.lastTexts, "Online") {
		t.Fatalf("Online for cameras of unknown state: %q", u.lastTexts)
	}
	f := feeds.feed(a.cams[0].DeviceID)
	f.avail, f.thumb, f.thumbAt = video.Online, solidPicture(320, 180, colorRGBA(90, 90, 90)), time.Now()
	frame(u, 1280, 800)
	if !slices.Contains(u.lastTexts, "Online") {
		t.Fatalf("no Online for a camera that showed a picture: %q", u.lastTexts)
	}
}

// I6: a tile that never gets a picture stops shimmering.
func TestFix_ShimmerStops(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	u.d.Settings.ReduceMotion = false
	var x routed
	liveClock(u, &x)
	for i := 0; i < 15*20; i++ { // 15 s at 50 ms
		x.advance(50 * time.Millisecond)
		x.frame(u, 1280, 800)
		x.r.WakeupTime()
	}
	x.advance(50 * time.Millisecond)
	x.frame(u, 1280, 800)
	if at, ok := x.r.WakeupTime(); ok && at.Sub(x.now) < time.Second {
		t.Fatalf("an idle Live screen still redraws in %v (a tile shimmers forever)", at.Sub(x.now))
	}
}

// I7: secondary text on accent fills meets AA.
func TestFix_DimmedTextOnAccentAA(t *testing.T) {
	restoreColours(t)
	for _, p := range []Palette{darkPalette, lightPalette} {
		for _, ac := range accents {
			setColours(p, ac.Base)
			c := onAccentDim()
			a := float64(c.A) / 255
			bl := func(f, b uint8) uint8 { return uint8(float64(f)*a + float64(b)*(1-a)) }
			got := color.NRGBA{bl(c.R, colAccent.R), bl(c.G, colAccent.G), bl(c.B, colAccent.B), 255}
			if r := contrast(got, colAccent); r < 4.5 {
				t.Errorf("dark=%v %s: dimmed text on the accent %.2f", p.Dark, ac.ID, r)
			}
		}
	}
}

// I8: "Camera not found" is readable on black video in light appearance.
func TestFix_LightTextOnVideo(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 2)
	u.d.Settings.Appearance = "light"
	u.OpenCamera("no-such-camera")
	img := renderAt(t, 800, 500, func(gtx layout.Context) { u.Layout(gtx) })
	bright := 0
	for y := 200; y < 300; y++ {
		for x := 250; x < 550; x++ {
			if img.RGBAAt(x, y).R > 170 {
				bright++
			}
		}
	}
	if bright < 20 {
		t.Fatalf("no light text on the black video in light appearance (%d bright pixels)", bright)
	}
}

// I9: a long camera name keeps the grid pill's buttons in the cell.
func TestFix_GridPillLongName(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	long := "A very long camera name that goes on and on and on, sixty ch"
	a.cams[0].Alias = long
	u, feeds := newTestUI(t, a)
	u.Start()
	u.Drain()
	for _, d := range a.cams {
		feeds.feed(d.DeviceID).frame = solidPicture(640, 360, colorRGBA(40, 140, 200))
	}
	u.ShowGrid()
	u.Drain()
	var x routed
	u.kbd = true
	x.frame(u, 1280, 800)
	u.kbd = true
	x.frame(u, 1280, 800)
	cell := u.grid.rects[0].Add(u.grid.origin)
	for _, l := range labelsIn(&x, image.Rect(0, 0, 1280, 800)) {
		_ = l
	}
	var open image.Rectangle
	for _, n := range []string{"Open camera"} {
		b, ok := boundsOf(&x, n) // the first is cell 0's
		if !ok {
			t.Fatal("no Open camera")
		}
		open = b
	}
	if !open.In(cell) {
		t.Fatalf("Open camera at %v leaves cell 0 %v with a long name", open, cell)
	}
}

// I9b: a button with a long label keeps its trailing chevron inside.
func TestFix_ButtonLongLabelKeepsTrail(t *testing.T) {
	var b widget.Clickable
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {
		gtx.Constraints.Max.X = 200
		u.button(gtx, &b, strings.Repeat("Front yard camera ", 4), BtnOpts{Variant: Secondary, Small: true, Trail: icDropDown})
	})
	p := newPix(t, 260, 40)
	var x routed
	img := p.frame(t, u, &x)
	inkIn := func(x0, x1 int) int {
		n := 0
		for y := 0; y < 32; y++ {
			for xx := x0; xx < x1; xx++ {
				if c := img.RGBAAt(xx, y); c.R > 150 {
					n++
				}
			}
		}
		return n
	}
	// 200 wide, 12 dp padding: the chevron is 174–188, after a 6 dp gap
	// that the (truncated) label must leave free.
	if gap, chev := inkIn(169, 173), inkIn(176, 188); gap > 0 || chev < 6 {
		t.Fatalf("label ink in the gap before the chevron: %d px; chevron ink %d px", gap, chev)
	}
}

// I10: closing Preferences gives the keyboard focus back.
func TestFix_PrefsEscReturnsFocus(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	var x routed
	x.frame(u, 1280, 800)
	for i := 0; i < 30 && u.ringTag != &u.side.events; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != &u.side.events {
		t.Fatal("Tab never reached Events")
	}
	x.key(",", key.ModShortcut)
	x.frame(u, 1280, 800)
	x.key(key.NameEscape, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.ringTag != &u.side.events {
		t.Fatalf("focus after closing Preferences: %v, want Events back", u.ringTag)
	}
}

// I11: the camera search is one line.
func TestFix_SearchSingleLine(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	frame(u, 1280, 800)
	u.live.search.Insert("pad\n")
	if s := u.live.search.Text(); strings.Contains(s, "\n") || !u.cameraMatches("Padest") {
		t.Fatalf("search text %q, want one line", s)
	}
}

// I12: an offline camera in the sidebar is told by more than colour.
func TestFix_SidebarOfflineNotColourOnly(t *testing.T) {
	u, a, feeds := signedInUI(t, 3)
	feeds.feed(a.cams[1].DeviceID).avail = video.Offline
	var x routed
	x.frame(u, 1280, 800)
	sidebarBounds(t, &x, u, a.cams[1].Name()+", offline")
}

// Re-graded minors.

// The slider's track shows on every surface it sits on.
func TestFix_SliderTrackVisibleOnGroups(t *testing.T) {
	restoreColours(t)
	for _, p := range []Palette{darkPalette, lightPalette} {
		setColours(p, accents[0].Base)
		for n, bg := range map[string]color.NRGBA{"surface": colSurface, "panel group": panelGroupFill(), "elevated": colElevated} {
			if r := contrast(sliderTrack(), bg); r < 1.5 {
				t.Errorf("dark=%v: inactive track on %s %.2f", p.Dark, n, r)
			}
		}
	}
}

// The app mark's camera stands out on every accent.
func TestFix_AppMarkGlyphContrast(t *testing.T) {
	restoreColours(t)
	for _, p := range []Palette{darkPalette, lightPalette} {
		for _, ac := range accents {
			setColours(p, ac.Base)
			if r := contrast(appMarkGlyph(), colAccent); r < 3 {
				t.Errorf("dark=%v %s: app mark glyph %.2f on the accent", p.Dark, ac.ID, r)
			}
		}
	}
}

// The shortcut list names what exists now.
func TestFix_ShortcutListCurrent(t *testing.T) {
	var keys, whats []string
	for _, s := range shortcuts {
		keys = append(keys, s.Keys)
		whats = append(whats, s.What)
	}
	all := strings.Join(keys, " | ")
	for _, want := range []string{shortcutKey("F"), "Shift+F10"} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in the shortcut list", want)
		}
	}
	if slices.Contains(whats, "Settings") {
		t.Error("the shortcut list still says Settings (it's Preferences)")
	}
	if !slices.ContainsFunc(whats, func(s string) bool { return strings.Contains(s, "Search cameras") }) {
		t.Error("no Search cameras in the shortcut list")
	}
}

// The camera search filters the sidebar only where the search is shown.
func TestFix_SidebarNotFilteredOffLive(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	u.live.search.SetText("pad")
	u.ShowEvents()
	u.Drain()
	var x routed
	x.frame(u, 1280, 800)
	sidebarBounds(t, &x, u, a.cams[1].Name())
}

var _ = op.Ops{}
var _ = paint.ColorOp{}
var _ = unit.Dp(0)
