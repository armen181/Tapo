package gui

import (
	"os"
	"slices"
	"testing"

	"gioui.org/io/key"
)

func TestShell_Destinations(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	for _, c := range []struct {
		d    Dest
		want Screen
	}{{DestEvents, ScreenEvents}, {DestSettings, ScreenSettings}, {DestLive, ScreenCameras}} {
		u.goDest(c.d)
		if u.Screen() != c.want {
			t.Fatalf("goDest(%v) → %v, want %v", c.d, u.Screen(), c.want)
		}
	}
	u.ShowGrid()
	u.goDest(DestSettings)
	u.goDest(DestLive)
	if u.Screen() != ScreenGrid {
		t.Fatalf("Live must return to the grid view, got %v", u.Screen())
	}
	for s, want := range map[Screen]Dest{ScreenCameras: DestLive, ScreenGrid: DestLive, ScreenCamera: DestLive, ScreenEvents: DestEvents, ScreenEvent: DestEvents, ScreenSettings: DestSettings} {
		if got := destOf(s); got != want {
			t.Errorf("destOf(%v) = %v, want %v", s, got, want)
		}
	}
}

func TestShell_CtrlNumberShortcuts(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	for _, c := range []struct {
		k    key.Name
		want Screen
	}{{"2", ScreenEvents}, {"3", ScreenSettings}, {"1", ScreenCameras}} {
		x.key(c.k, key.ModShortcut)
		x.frame(u, 1280, 800)
		if u.Screen() != c.want {
			t.Fatalf("Ctrl+%s → %v, want %v", c.k, u.Screen(), c.want)
		}
	}
}

func TestShell_RailWideBottomBarCompact(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	frame(u, 1280, 800)
	if len(u.navRects) != 3 || u.navRects[0].Max.X > 80 || u.navRects[0].Dy() < 56 {
		t.Fatalf("wide: rects %v (rail items 80 dp wide, 56 dp tall, on the left)", u.navRects)
	}
	frame(u, 400, 700)
	if len(u.navRects) != 3 || u.navRects[0].Min.Y < 700-64 {
		t.Fatalf("compact: rects %v (bottom bar)", u.navRects)
	}
	u.OpenCamera(a.cams[0].DeviceID)
	frame(u, 400, 700)
	if len(u.navRects) != 0 {
		t.Fatal("the bottom bar must hide on the camera screen")
	}
	frame(u, 1280, 800)
	if len(u.navRects) != 3 {
		t.Fatal("the rail stays on the camera screen in wide windows")
	}
}

func TestShell_TabAfterScreenChange(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	var x routed
	x.frame(u, 1280, 800)
	for i := 0; i < 10 && u.ringTag != &u.shell.dest[DestEvents]; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 1280, 800)
	}
	if u.ringTag != &u.shell.dest[DestEvents] {
		t.Fatalf("Tab never reached the Events rail item (ring on %v)", u.ringTag)
	}
	x.key(key.NameReturn, 0)
	x.frame(u, 1280, 800)
	if u.Screen() != ScreenEvents {
		t.Fatalf("screen %v", u.Screen())
	}
	x.r.MoveFocus(key.FocusForward)
	x.frame(u, 1280, 800)
	if u.ringTag == nil {
		t.Fatal("after the screen changed, Tab must land on a visible control")
	}
}

func TestShell_EscChainOrder(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	u.setFullscreen(true)
	u.openMenu(&u.shell.account, []MenuItem{{Label: "x"}}, nil, TipBelow)
	u.escape()
	if u.menu.owner != nil || !u.fullscreen || u.Screen() != ScreenCamera {
		t.Fatalf("1st Esc: menu %v fullscreen %v screen %v", u.menu.owner != nil, u.fullscreen, u.Screen())
	}
	u.escape()
	if u.fullscreen || u.Screen() != ScreenCamera {
		t.Fatalf("2nd Esc: fullscreen %v screen %v", u.fullscreen, u.Screen())
	}
	u.escape()
	if u.Screen() != ScreenCameras {
		t.Fatalf("3rd Esc: screen %v", u.Screen())
	}
}

func TestShell_ShortcutSheet(t *testing.T) {
	for _, k := range []struct {
		name key.Name
		mods key.Modifiers
	}{{"?", key.ModShift}, {key.NameF1, 0}} {
		u, _, _ := signedInUI(t, 4)
		var x routed
		x.frame(u, 1280, 800)
		x.key(k.name, k.mods)
		x.frame(u, 1280, 800)
		if u.dlg.d == nil || u.dlg.d.Title != "Keyboard shortcuts" {
			t.Fatalf("%s: dialog %+v", k.name, u.dlg.d)
		}
		u.escape()
		if u.dlg.d != nil {
			t.Fatalf("%s: Esc must close the sheet", k.name)
		}
	}
	if len(shortcuts) < 15 {
		t.Fatalf("only %d shortcuts listed", len(shortcuts))
	}
}

func TestShell_AccountMenuSignsOut(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	frame(u, 1280, 800)
	u.openAccountMenu()
	if u.menu.owner != &u.shell.account || len(u.menu.items) != 2 || !u.menu.items[0].Disabled || u.menu.items[1].Label != "Sign out" {
		t.Fatalf("menu %+v", u.menu.items)
	}
	u.chooseMenu(1)
	if u.Screen() != ScreenSignIn {
		t.Fatalf("screen %v", u.Screen())
	}
}

func TestShell_WindowTitle(t *testing.T) {
	var titles []string
	u, a, _ := signedInUI(t, 2)
	u.d.SetTitle = func(s string) { titles = append(titles, s) }
	u.OpenCamera(a.cams[0].DeviceID)
	u.ShowSettings()
	u.ShowSettings()
	want := []string{a.cams[0].Name() + " — Tapo Viewer", "Settings — Tapo Viewer"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %q, want %q", titles, want)
	}
	for s, w := range map[Screen]string{ScreenCameras: "Tapo Viewer", ScreenEvents: "Events — Tapo Viewer", ScreenSignIn: "Tapo Viewer"} {
		if got := windowTitle(s, "x"); got != w {
			t.Errorf("windowTitle(%v) = %q, want %q", s, got, w)
		}
	}
}

func TestSettings_NewFieldsDefaultsAndValidation(t *testing.T) {
	p := t.TempDir() + "/s.json"
	if err := os.WriteFile(p, []byte(`{"defaultQuality":"4K","textScale":3,"panel":"bogus","liveView":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(p)
	if s.DefQuality != "" || s.TextScale != 0 || s.Panel != "" || s.LiveView != "" || s.NoSingleKeys || s.KeepControls || s.HideCamList || s.ReduceMotion {
		t.Fatalf("%+v", s)
	}
	if err := os.WriteFile(p, []byte(`{"defaultQuality":"VGA","panel":"info","liveView":"grid","keepControls":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s = LoadSettings(p)
	if s.DefQuality != "VGA" || s.Panel != "info" || s.LiveView != "grid" || !s.KeepControls {
		t.Fatalf("%+v", s)
	}
}
