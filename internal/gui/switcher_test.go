package gui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"

	"github.com/armen181/Tapo/internal/tapo"
)

func labels(items []switchItem) []string {
	var out []string
	for _, it := range items {
		out = append(out, it.label)
	}
	return out
}

func TestSwitchMatches_Ranking(t *testing.T) {
	var items []switchItem
	for _, n := range []string{"Padest", "dem_aj", "varot_durs", "verev_aj"} {
		d := tapo.Device{DeviceID: n, Alias: n}
		items = append(items, switchItem{cam: &d, label: n})
	}
	if got := labels(switchMatches(items, "aj")); !slices.Equal(got, []string{"dem_aj", "verev_aj"}) {
		t.Fatalf(`"aj" → %q`, got)
	}
	if got := labels(switchMatches(items, "va")); !slices.Equal(got, []string{"varot_durs", "verev_aj"}) {
		t.Fatalf(`"va" → %q (prefix, then subsequence)`, got)
	}
	if got := labels(switchMatches(items, "PAD")); !slices.Equal(got, []string{"Padest"}) {
		t.Fatalf(`"PAD" → %q (case-insensitive)`, got)
	}
	if got := switchMatches(items, ""); len(got) != 4 {
		t.Fatalf(`"" → %d items, want all`, len(got))
	}
}

func switcherOn(t *testing.T, cams int, w, h int) (*UI, *routed) {
	t.Helper()
	u, _, _ := signedInUI(t, cams)
	u.recordTexts = true
	x := &routed{}
	x.frame(u, w, h)
	x.key("K", key.ModShortcut)
	x.frame(u, w, h)
	x.frame(u, w, h)
	return u, x
}

func typeText(u *UI, x *routed, w, h int, s string) {
	x.r.Queue(key.EditEvent{Text: s})
	x.frame(u, w, h)
	x.frame(u, w, h)
}

func TestSwitcher_CtrlKOpensAndFocuses(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	if !u.switcher.open {
		t.Fatal("Ctrl+K didn't open the switcher")
	}
	if !x.r.Source().Focused(&u.switcher.q) {
		t.Fatal("the switcher's field doesn't have the focus")
	}
}

func TestSwitcher_EnterOpensCamera(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	typeText(u, x, 1280, 800, "pad")
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if u.switcher.open || u.Screen() != ScreenCamera || u.cameraID != "Padest-id" {
		t.Fatalf("open %v screen %v camera %q", u.switcher.open, u.Screen(), u.cameraID)
	}
}

func TestSwitcher_AltEnterShowsInGrid(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	typeText(u, x, 1280, 800, "pad")
	x.key(key.NameReturn, key.ModAlt)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenGrid || len(u.grid.cells) == 0 || u.grid.cells[0].DeviceID != "Padest-id" {
		t.Fatalf("screen %v; Alt+Enter should show Padest in the grid", u.Screen())
	}
}

func TestSwitcher_GoToItems(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	typeText(u, x, 1280, 800, "eve")
	if !slices.Contains(labels(u.switcher.items), "Events") {
		t.Fatalf("results %q, want Events", labels(u.switcher.items))
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenEvents {
		t.Fatalf("screen %v after Enter on Events", u.Screen())
	}
}

func TestSwitcher_NoResults(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	typeText(u, x, 1280, 800, "zzz")
	if !hasText(u, "No results") {
		t.Fatalf("texts %q", u.lastTexts)
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCameras {
		t.Fatalf("Enter with no results went to %v", u.Screen())
	}
}

func TestSwitcher_LongNameEllipsizes(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	long := strings.Repeat("Garage camera on the left ", 3)[:60]
	a.mu.Lock()
	a.cams[1].Alias = long
	a.mu.Unlock()
	u.recordTexts = true
	x := &routed{}
	x.frame(u, 600, 700)
	x.key("K", key.ModShortcut)
	x.frame(u, 600, 700)
	x.frame(u, 600, 700)
	b, ok := menuItemBounds(x, long) // the last node: the switcher is drawn on top
	if !ok {
		t.Fatal("no row for the long name")
	}
	if !b.In(u.switcher.rect) {
		t.Fatalf("row %v outside the switcher %v", b, u.switcher.rect)
	}
}

func TestSwitcher_EscClosesOnlySwitcher(t *testing.T) {
	u, a, feeds := signedInUI(t, 3)
	f := feeds.feed(a.cams[0].DeviceID)
	f.frame = testPicture(1280, 720, colorRGBA(40, 140, 200))
	u.OpenCamera(a.cams[0].DeviceID)
	u.setFullscreen(true)
	x := &routed{}
	x.frame(u, 1280, 800)
	x.key("K", key.ModShortcut)
	x.frame(u, 1280, 800)
	if !u.switcher.open {
		t.Fatal("Ctrl+K didn't open the switcher on the fullscreen camera")
	}
	x.key(key.NameEscape, 0)
	x.frame(u, 1280, 800)
	if u.switcher.open || !u.fullscreen || u.Screen() != ScreenCamera {
		t.Fatalf("Esc: switcher %v fullscreen %v screen %v", u.switcher.open, u.fullscreen, u.Screen())
	}
}

func TestSwitcher_ArrowsMoveSelection(t *testing.T) {
	u, x := switcherOn(t, 4, 1280, 800)
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	want := u.switcher.items[2]
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if want.cam == nil || u.Screen() != ScreenCamera || u.cameraID != want.cam.DeviceID {
		t.Fatalf("↓↓ Enter: screen %v camera %q, want the third result %q", u.Screen(), u.cameraID, want.label)
	}
}

func TestEvents_KeysIgnoredWithSwitcher(t *testing.T) {
	u, _, _ := clipEvents(t, 6)
	var x routed
	x.frame(u, 1280, 800)
	items := u.evs.shown
	u.rowButton(items[0].ID).Click()
	x.frame(u, 1280, 800)
	x.key("K", key.ModShortcut)
	x.frame(u, 1280, 800)
	x.key(key.NameDownArrow, 0)
	x.frame(u, 1280, 800)
	if u.evs.sel != items[0].ID {
		t.Fatalf("↓ in the switcher moved the event selection to %q", u.evs.sel)
	}
}
