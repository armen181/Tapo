package gui

import (
	"image"
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"
)

// extent is the bounding box of the pixels near colour c.
func extent(img *image.RGBA, c color.NRGBA, tol int) (image.Rectangle, int) {
	// Only pixels whose 3x3 neighbourhood all match count: a filled shape's
	// inside, not the antialiased edges of other shapes that happen to
	// pass through c (they vary between GPUs and software renderers).
	match := func(x, y int) bool { return nearColour(img.RGBAAt(x, y), c, tol) }
	r, n := image.Rectangle{}, 0
	b := img.Bounds()
	for y := b.Min.Y + 1; y < b.Max.Y-1; y++ {
		for x := b.Min.X + 1; x < b.Max.X-1; x++ {
			inside := true
			for dy := -1; dy <= 1 && inside; dy++ {
				for dx := -1; dx <= 1 && inside; dx++ {
					inside = match(x+dx, y+dy)
				}
			}
			if !inside {
				continue
			}
			p := image.Rect(x, y, x+1, y+1)
			if n == 0 {
				r = p
			} else {
				r = r.Union(p)
			}
			n++
		}
	}
	if n > 0 {
		r = r.Inset(-1).Intersect(b) // the edge pixels around the inside
	}
	return r, n
}

// menuKit is a button that opens a menu, and a wide button under where
// the menu shows.
type menuKit struct {
	open, under widget.Clickable
	items       []MenuItem
	picked      int
	underHits   int
}

func (k *menuKit) layout(u *UI, gtx layout.Context) {
	if k.open.Clicked(gtx) {
		u.openMenu(&k.open, k.items, func(i int) { k.picked = i }, TipBelow)
	}
	if k.under.Clicked(gtx) {
		k.underHits++
	}
	at(gtx, 20, 100, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = 220
		return u.button(gtx, &k.under, "Under", BtnOpts{Variant: Secondary, Wide: true})
	})
	at(gtx, 20, 20, func(gtx layout.Context) layout.Dimensions {
		d := u.button(gtx, &k.open, "Menu", BtnOpts{Variant: Secondary})
		u.menuAnchor(gtx, &k.open, d.Size)
		return d
	})
}

func newMenuKit(t *testing.T, motion bool) (*UI, *menuKit) {
	k := &menuKit{items: []MenuItem{{Label: "One"}, {Label: "Two"}, {Label: "Snapshot", Shortcut: "S"}}, picked: -1}
	u, _ := kitUI(t, k.layout)
	u.d.Settings.ReduceMotion = !motion
	return u, k
}

func TestMenu_OpensWithFadeAndScale(t *testing.T) {
	u, _ := newMenuKit(t, true)
	p := newPix(t, 360, 240)
	var x routed
	p.frame(t, u, &x)
	x.click(f32.Pt(40, 36))
	p.frame(t, u, &x) // opens
	x.advance(30 * time.Millisecond)
	_, early := extent(p.frame(t, u, &x), colElevated, 2)
	x.advance(400 * time.Millisecond)
	full, settled := extent(p.frame(t, u, &x), colElevated, 2)
	if settled < 2000 || early >= settled*9/10 {
		t.Fatalf("menu pixels: %d at 30 ms, %d settled (%v) — want it to fade and grow in", early, settled, full)
	}
}

func TestMenu_ClosingGhostPassesClicks(t *testing.T) {
	u, k := newMenuKit(t, true)
	p := newPix(t, 360, 240)
	var x routed
	p.frame(t, u, &x)
	x.click(f32.Pt(40, 36))
	p.frame(t, u, &x)
	x.advance(400 * time.Millisecond)
	img := p.frame(t, u, &x)
	menu, _ := extent(img, colElevated, 2)
	if !menu.Overlaps(image.Rect(20, 100, 240, 132)) {
		t.Fatalf("menu %v doesn't cover the button under it", menu)
	}
	x.click(f32.Pt(60, float32(menu.Min.Y+18))) // "One"
	p.frame(t, u, &x)
	if k.picked != 0 {
		t.Fatalf("picked %d, want 0", k.picked)
	}
	x.advance(40 * time.Millisecond)
	img = p.frame(t, u, &x)
	if c := img.RGBAAt(menu.Min.X+40, menu.Min.Y+4); nearColour(c, colBg, 2) { // above the button under it
		t.Fatalf("no fading menu 40 ms after picking (pixel %v is the background)", c)
	}
	x.click(f32.Pt(200, 116)) // on the button, under the fading menu
	p.frame(t, u, &x)
	if k.underHits != 1 {
		t.Fatalf("the click under the fading menu reached %d buttons", k.underHits)
	}
}

func TestMenu_RapidToggleEndsClosed(t *testing.T) {
	u, k := newMenuKit(t, true)
	p := newPix(t, 360, 240)
	var x routed
	p.frame(t, u, &x)
	for i := 0; i < 4; i++ {
		u.openMenu(&k.open, k.items, func(int) {}, TipBelow) // toggles
		x.advance(12 * time.Millisecond)
		p.frame(t, u, &x)
	}
	x.advance(500 * time.Millisecond)
	img := p.frame(t, u, &x)
	if u.menu.owner != nil {
		t.Fatal("menu still open after an even number of toggles")
	}
	if _, n := extent(img, colElevated, 2); n > 50 {
		t.Fatalf("%d menu pixels still drawn after closing", n)
	}
}

func TestMenu_ShortcutShown(t *testing.T) {
	u, k := newMenuKit(t, false)
	u.recordTexts = true
	var x routed
	x.frame(u, 360, 240)
	u.openMenu(&k.open, k.items, func(int) {}, TipBelow)
	x.frame(u, 360, 240)
	if !slices.Contains(u.lastTexts, "S") || !slices.Contains(u.lastTexts, "Snapshot") {
		t.Fatalf("texts %q", u.lastTexts)
	}
}

// ctxKit is an area with a right-click menu.
type ctxKit struct {
	area   widget.Clickable
	picked int
}

func (k *ctxKit) layout(u *UI, gtx layout.Context) {
	at(gtx, 0, 0, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Max
		d := u.listRow(gtx, &k.area, false, func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: sz}
		})
		u.contextMenu(gtx, &k.area, d.Size, func() []MenuItem {
			return []MenuItem{{Label: "Open"}, {Label: "Show in grid"}, {Label: "Info"}}
		}, func(i int) { k.picked = i })
		return d
	})
}

func TestContextMenu_RightClickOpensAtPointer(t *testing.T) {
	k := &ctxKit{picked: -1}
	u, _ := kitUI(t, k.layout)
	p := newPix(t, 480, 320)
	var x routed
	p.frame(t, u, &x)
	x.send(pointer.Move, f32.Pt(150, 100), 0)
	x.send(pointer.Press, f32.Pt(150, 100), pointer.ButtonSecondary)
	x.send(pointer.Release, f32.Pt(150, 100), 0)
	p.frame(t, u, &x)
	m, n := extent(p.frame(t, u, &x), colElevated, 2)
	if n < 1000 || abs(m.Min.X-150) > 4 || abs(m.Min.Y-100) > 4 {
		t.Fatalf("menu at %v (%d px), want its corner at the pointer (150, 100)", m, n)
	}
	x.click(f32.Pt(float32(m.Min.X+30), float32(m.Min.Y+18)))
	p.frame(t, u, &x)
	if k.picked != 0 {
		t.Fatalf("picked %d", k.picked)
	}
	// Near the bottom-right corner it opens up and to the left.
	x.send(pointer.Move, f32.Pt(470, 310), 0)
	x.send(pointer.Press, f32.Pt(470, 310), pointer.ButtonSecondary)
	x.send(pointer.Release, f32.Pt(470, 310), 0)
	p.frame(t, u, &x)
	m, _ = extent(p.frame(t, u, &x), colElevated, 2)
	if m.Max.X > 480 || m.Max.Y > 320 || m.Min.X < 0 || m.Min.Y < 0 {
		t.Fatalf("menu %v leaves the 480×320 window", m)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func TestContextMenu_ShiftF10OnFocused(t *testing.T) {
	k := &ctxKit{picked: -1}
	u, _ := kitUI(t, k.layout)
	var x routed
	x.frame(u, 480, 320)
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 480, 320)
	x.key(key.NameF10, key.ModShift)
	x.frame(u, 480, 320)
	if u.menu.ctx != &k.area {
		t.Fatal("Shift+F10 on the focused area didn't open its menu")
	}
}

func TestDialog_ButtonsEqualWidth(t *testing.T) {
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {})
	u.openDialog(Dialog{Title: "Restart Padest?", Text: "The camera goes offline for about a minute.", Confirm: "Restart", Danger: true})
	var x routed
	x.frame(u, 800, 600)
	x.frame(u, 800, 600)
	ok, ok1 := boundsOf(&x, "Restart")
	cancel, ok2 := boundsOf(&x, "Cancel")
	if !ok1 || !ok2 {
		t.Fatal("dialog buttons not found")
	}
	if abs(ok.Dx()-cancel.Dx()) > 1 || ok.Min.Y != cancel.Min.Y {
		t.Fatalf("buttons %v and %v: want equal widths side by side", ok, cancel)
	}
}

func TestDialog_ScalesInAndFadesOut(t *testing.T) {
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {})
	u.d.Settings.ReduceMotion = false
	p := newPix(t, 800, 600)
	var x routed
	p.frame(t, u, &x)
	u.openDialog(Dialog{Title: "Sign out?", Confirm: "Sign out"})
	p.frame(t, u, &x)
	x.advance(30 * time.Millisecond)
	early, _ := extent(p.frame(t, u, &x), colElevated, 3)
	x.advance(700 * time.Millisecond)
	full, _ := extent(p.frame(t, u, &x), colElevated, 3)
	if early.Dx() >= full.Dx() || full.Dx() < 200 {
		t.Fatalf("dialog width %d at 30 ms, %d settled: want it to grow in", early.Dx(), full.Dx())
	}
	u.closeDialog()
	p.frame(t, u, &x)
	x.advance(40 * time.Millisecond)
	if _, n := extent(p.frame(t, u, &x), colElevated, 12); n < 1000 {
		t.Fatalf("dialog gone at once on close (%d px at 40 ms)", n)
	}
	x.advance(400 * time.Millisecond)
	if _, n := extent(p.frame(t, u, &x), colElevated, 3); n > 50 {
		t.Fatalf("dialog still drawn 440 ms after closing (%d px)", n)
	}
}

// sheetKit is a full-window button (the video) under a sheet from the right.
type sheetKit struct {
	video, opener, inside widget.Clickable
	st                    sheetState
	videoHits             int
}

func (k *sheetKit) layout(u *UI, gtx layout.Context) {
	if k.video.Clicked(gtx) {
		k.videoHits++
	}
	if k.opener.Clicked(gtx) {
		k.st.toggle(u, &k.opener)
	}
	sz := gtx.Constraints.Max
	u.listRow(gtx, &k.video, false, func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: sz} })
	at(gtx, 10, 10, func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, &k.opener, "Panel", BtnOpts{Variant: Secondary})
	})
	u.sheet(gtx, SheetRight, &k.st, &k.inside, func(gtx layout.Context) layout.Dimensions {
		return at(gtx, 16, 16, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &k.inside, "Inside", BtnOpts{Variant: Secondary})
		})
	})
}

func TestSheet_SlidesOutAndTakesNoInput(t *testing.T) {
	k := &sheetKit{}
	u, _ := kitUI(t, k.layout)
	u.d.Settings.ReduceMotion = false
	p := newPix(t, 800, 500)
	var x routed
	p.frame(t, u, &x)
	k.st.toggle(u, nil)
	for i := 0; i < 30; i++ {
		x.advance(20 * time.Millisecond)
		p.frame(t, u, &x)
	}
	k.st.toggle(u, nil) // close
	p.frame(t, u, &x)
	x.advance(100 * time.Millisecond)
	img := p.frame(t, u, &x)
	left := runFromRight(img, 250, colElevated, 3)
	if left >= 800 || left <= 800-320 {
		t.Fatalf("sheet's left edge at x=%d 100 ms after closing: want it part-way out", left)
	}
	x.click(f32.Pt(float32(left+20), 250))
	p.frame(t, u, &x)
	if k.videoHits != 1 {
		t.Fatalf("a click on the closing sheet reached the video %d times", k.videoHits)
	}
	x.advance(600 * time.Millisecond)
	if left := runFromRight(p.frame(t, u, &x), 250, colElevated, 3); left < 800 {
		t.Fatalf("sheet still drawn after closing (edge at %d)", left)
	}
}

// runFromRight is where a run of colour c that ends at the right edge of
// row y begins (the width when there is none).
func runFromRight(img *image.RGBA, y int, c color.NRGBA, tol int) int {
	x := img.Bounds().Dx()
	for x > 0 && nearColour(img.RGBAAt(x-1, y), c, tol) {
		x--
	}
	return x
}

func TestSheet_FocusMovesInAndBack(t *testing.T) {
	k := &sheetKit{}
	u, _ := kitUI(t, k.layout)
	var x routed
	x.frame(u, 800, 500)
	x.r.MoveFocus(key.FocusForward) // the opener (the video row is first? tab to the opener)
	x.frame(u, 800, 500)
	for u.ringTag != &k.opener {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 800, 500)
		if u.frameNo > 50 {
			t.Fatal("never reached the opener with Tab")
		}
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 800, 500)
	x.frame(u, 800, 500)
	if u.ringTag != &k.inside {
		t.Fatalf("focus after opening from the keyboard: %v, want the sheet's first control", u.ringTag)
	}
	k.st.toggle(u, nil)
	x.frame(u, 800, 500)
	x.frame(u, 800, 500)
	if u.ringTag != &k.opener {
		t.Fatalf("focus after closing: %v, want the opener back", u.ringTag)
	}
}

func TestTooltip_ClampedToWindow(t *testing.T) {
	var b widget.Clickable
	u, c := kitUI(t, func(u *UI, gtx layout.Context) {
		at(gtx, 300-32, 0, func(gtx layout.Context) layout.Dimensions {
			return u.iconBtn(gtx, &b, icFullscreen, "Fullscreen, and a long tip (F)", IconOpts{})
		})
	})
	p := newPix(t, 300, 120)
	var x routed
	p.frame(t, u, &x)
	x.send(pointer.Move, f32.Pt(300-16, 16), 0)
	p.frame(t, u, &x)
	c.t = c.t.Add(time.Second)
	x.advance(time.Second)
	img := p.frame(t, u, &x)
	tip, n := extent(img, colElevated, 2)
	if n < 300 || tip.Max.X > 300-6 || tip.Min.X < 0 {
		t.Fatalf("tooltip at %v (%d px) in a 300 px window", tip, n)
	}
}

// TestTooltip_SizedToItsText: a tooltip fits its text even when the
// button's caller passes a minimum size (as a Stack's expanded child gets).
func TestTooltip_SizedToItsText(t *testing.T) {
	var b widget.Clickable
	u, c := kitUI(t, func(u *UI, gtx layout.Context) {
		gtx.Constraints.Min = gtx.Constraints.Max
		at(gtx, 20, 0, func(gtx layout.Context) layout.Dimensions {
			return u.iconBtn(gtx, &b, icFullscreen, "Fullscreen (F)", IconOpts{})
		})
	})
	p := newPix(t, 300, 160)
	var x routed
	p.frame(t, u, &x)
	x.send(pointer.Move, f32.Pt(36, 16), 0)
	p.frame(t, u, &x)
	c.t = c.t.Add(time.Second)
	x.advance(time.Second)
	tip, n := extent(p.frame(t, u, &x), colElevated, 2)
	if n == 0 || tip.Dy() > 40 || tip.Dx() > 160 {
		t.Fatalf("tooltip %v (%d px): want a box sized to \"Fullscreen (F)\"", tip, n)
	}
}

func TestToast_HUDBottomCentre(t *testing.T) {
	u, _ := kitUI(t, func(u *UI, gtx layout.Context) {})
	p := newPix(t, 800, 400)
	var x routed
	u.toastFor("Snapshot saved", 4*time.Second)
	img := p.frame(t, u, &x)
	hud, n := extent(img, colElevated, 2)
	if n < 1000 || abs((hud.Min.X+hud.Max.X)/2-400) > 2 || hud.Max.Y < 300 {
		t.Fatalf("toast at %v (%d px), want it centred near the bottom", hud, n)
	}
}

func TestAppearance_SwitchRecoloursOpenMenu(t *testing.T) {
	restoreColours(t)
	u, k := newMenuKit(t, false)
	p := newPix(t, 360, 240)
	var x routed
	p.frame(t, u, &x)
	u.openMenu(&k.open, k.items, func(int) {}, TipBelow)
	if _, n := extent(p.frame(t, u, &x), darkPalette.Elevated, 2); n < 1000 {
		t.Fatalf("dark menu not drawn (%d px)", n)
	}
	u.d.Settings.Appearance = "light"
	img := p.frame(t, u, &x)
	if _, n := extent(img, lightPalette.Elevated, 2); n < 1000 {
		t.Fatalf("menu not recoloured on the next frame (%d light px)", n)
	}
	if u.menu.owner == nil {
		t.Fatal("switching appearance closed the menu")
	}
}
