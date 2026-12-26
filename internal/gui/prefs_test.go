package gui

import (
	"slices"
	"strings"
	"testing"

	"gioui.org/io/key"
)

func TestPrefs_OpenKeys(t *testing.T) {
	for _, open := range []func(u *UI, x *routed){
		func(u *UI, x *routed) { x.key(",", key.ModShortcut) },
		func(u *UI, x *routed) { x.key("3", key.ModShortcut) },
		func(u *UI, x *routed) {
			u.openAccountMenu()
			x.frame(u, 1280, 800)
			for i, it := range u.menu.items {
				if it.Label == "Preferences…" {
					u.chooseMenu(i)
				}
			}
		},
	} {
		u, _, _ := signedInUI(t, 3)
		var x routed
		x.frame(u, 1280, 800)
		open(u, &x)
		x.frame(u, 1280, 800)
		if !u.prefs.open || u.Screen() != ScreenCameras {
			t.Fatalf("Preferences open %v over %v, want open over Live", u.prefs.open, u.Screen())
		}
	}
}

func TestPrefs_EscCloses(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	var x routed
	x.frame(u, 1280, 800)
	x.key(",", key.ModShortcut)
	x.frame(u, 1280, 800)
	x.key(key.NameEscape, 0)
	x.frame(u, 1280, 800)
	if u.prefs.open || u.Screen() != ScreenCameras {
		t.Fatalf("Esc: open %v screen %v", u.prefs.open, u.Screen())
	}
}

func TestPrefs_SixTabsKeys(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsGeneral)
	var x routed
	x.frame(u, 1280, 800)
	for _, name := range []string{"General", "Appearance", "Video", "Notifications", "Account", "About"} {
		if _, ok := boundsOf(&x, name); !ok {
			t.Fatalf("no %q tab", name)
		}
	}
	first := &u.prefs.tabs[0]
	for i := 0; i < 40 && u.ringTag != first; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != first {
		t.Fatal("Tab never reached the tabs")
	}
	x.key(key.NameRightArrow, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.prefs.tab != prefsAppearance {
		t.Fatalf("Right: tab %d, want Appearance", u.prefs.tab)
	}
}

func TestPrefs_AppearanceLight(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsAppearance)
	var x routed
	x.frame(u, 1280, 800)
	x.click(centre(t, &x, "Light"))
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.d.Settings.Appearance != "light" || colBg != lightPalette.Bg {
		t.Fatalf("appearance %q, bg %v", u.d.Settings.Appearance, colBg)
	}
	u.Drain()
	if LoadSettings(u.d.Settings.path).Appearance != "light" {
		t.Fatal("not saved")
	}
}

func TestPrefs_AccentSwatchSaves(t *testing.T) {
	restoreColours(t)
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsAppearance)
	var x routed
	x.frame(u, 1280, 800)
	x.click(centre(t, &x, "Purple"))
	x.frame(u, 1280, 800)
	if u.d.Settings.Accent != "purple" {
		t.Fatalf("accent %q", u.d.Settings.Accent)
	}
	x.click(centre(t, &x, "System accent"))
	x.frame(u, 1280, 800)
	if u.d.Settings.Accent != "" {
		t.Fatalf("System accent: %q", u.d.Settings.Accent)
	}
}

func TestPrefs_ReduceTransparencySaves(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsAppearance)
	var x routed
	x.frame(u, 1280, 800)
	x.click(centre(t, &x, "Reduce transparency"))
	x.frame(u, 1280, 800)
	if !u.d.Settings.ReduceTransparency {
		t.Fatal("Reduce transparency not set")
	}
}

func TestPrefs_FullWindowBelow720(t *testing.T) {
	u, _, _ := signedInUI(t, 3)
	u.openPrefs(prefsGeneral)
	frame(u, 700, 700)
	if r := u.prefs.rect; r.Dx() != 700 || r.Dy() != 700 {
		t.Fatalf("panel %v in a 700×700 window, want the whole window", r)
	}
	frame(u, 1280, 800)
	if r := u.prefs.rect; r.Dx() != 680 {
		t.Fatalf("panel %v at 1280, want 680 wide", r)
	}
}

func TestPrefs_EveryStage7SettingPresent(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	u.d.CanNotify = func() bool { return true }
	u.d.Notify = func(string, string, func()) error { return nil }
	u.d.Alerts = &fakeAlerts{}
	u.recordTexts = true
	var all []string
	for tab := 0; tab < prefsTabs; tab++ {
		u.openPrefs(tab)
		u.Drain()
		frame(u, 1280, 900)
		all = append(all, u.lastTexts...)
	}
	for _, want := range []string{
		a.cams[0].Name(), "Send a test notification", "Quality for new cameras", "Keep video controls visible",
		"Listening volume", "Text size", "Reduce motion", "Single-key shortcuts", "Sign out", "FFmpeg", "Version",
		"Default live view", "Reduce transparency", "Accent colour",
	} {
		if !slices.ContainsFunc(all, func(s string) bool { return strings.Contains(s, want) }) {
			t.Errorf("no %q in Preferences", want)
		}
	}
}

func TestPrefs_ScreenTakesNoInputWhileOpen(t *testing.T) {
	u, a, _ := signedInUI(t, 3)
	var x routed
	x.frame(u, 1280, 800)
	tile := tileBounds(t, &x, u, a.cams[0].Name())
	u.openPrefs(prefsGeneral)
	x.frame(u, 1280, 800)
	x.click(mid(tile))
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenCameras {
		t.Fatalf("a click under Preferences opened %v", u.Screen())
	}
}
