package gui

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/appearance"
)

func surfacesOf(p Palette) map[string]color.NRGBA {
	return map[string]color.NRGBA{"bg": p.Bg, "sidebar": p.Sidebar, "surface": p.Surface, "elevated": p.Elevated}
}

func palettes() map[string]Palette {
	return map[string]Palette{"dark": darkPalette, "light": lightPalette}
}

func TestPalette_TextContrast(t *testing.T) {
	for pn, p := range palettes() {
		for sn, s := range surfacesOf(p) {
			if c := contrast(p.Text, s); c < 4.5 {
				t.Errorf("%s: text on %s = %.2f", pn, sn, c)
			}
			if c := contrast(p.TextSecondary, s); c < 4.5 {
				t.Errorf("%s: secondary text on %s = %.2f", pn, sn, c)
			}
		}
	}
}

func TestPalette_TextOnControls(t *testing.T) {
	for pn, p := range palettes() {
		for sn, s := range map[string]color.NRGBA{"control": p.Control, "hover": p.ControlHover, "pressed": p.ControlPressed} {
			if c := contrast(p.Text, s); c < 4.5 {
				t.Errorf("%s: text on %s = %.2f", pn, sn, c)
			}
		}
		if c := contrast(p.TextSecondary, p.Control); c < 4.5 {
			t.Errorf("%s: secondary text on control = %.2f", pn, c)
		}
		for sn, s := range map[string]color.NRGBA{"control": p.Control, "hover": p.ControlHover} {
			if c := contrast(p.Error, s); c < 4.5 { // Danger buttons
				t.Errorf("%s: error text on %s = %.2f", pn, sn, c)
			}
		}
	}
}

func TestPalette_EdgesAndStatus(t *testing.T) {
	for pn, p := range palettes() {
		for sn, s := range map[string]color.NRGBA{"surface": p.Surface, "elevated": p.Elevated, "bg": p.Bg} {
			if c := contrast(p.ControlEdge, s); c < 3 {
				t.Errorf("%s: control edge on %s = %.2f", pn, sn, c)
			}
		}
		status := map[string]color.NRGBA{"live": p.Live, "warn": p.Warn, "error": p.Error, "offline": p.Offline, "person": p.Person, "motion": p.Motion}
		for name, c := range status {
			for sn, s := range map[string]color.NRGBA{"surface": p.Surface, "elevated": p.Elevated} {
				if r := contrast(c, s); r < 4.5 {
					t.Errorf("%s: %s on %s = %.2f", pn, name, sn, r)
				}
			}
		}
	}
}

func TestAccent_AllDerivedPass(t *testing.T) {
	if len(accents) != 9 {
		t.Fatalf("%d accents, want 9", len(accents))
	}
	for pn, p := range palettes() {
		for _, a := range accents {
			fill, on, text, focus := deriveAccent(a.Base, p)
			if c := contrast(on, fill); c < 4.5 {
				t.Errorf("%s/%s: text on fill = %.2f", pn, a.ID, c)
			}
			for sn, s := range surfacesOf(p) {
				if c := contrast(text, s); c < 4.5 {
					t.Errorf("%s/%s: accent text on %s = %.2f", pn, a.ID, sn, c)
				}
			}
			if focus.A < 185 || focus.A > 197 {
				t.Errorf("%s/%s: focus alpha %d", pn, a.ID, focus.A)
			}
		}
	}
}

func TestAccent_YellowUsesBlackText(t *testing.T) {
	_, on, _, _ := deriveAccent(accentByID("yellow").Base, darkPalette)
	if on != (color.NRGBA{A: 0xFF}) {
		t.Fatalf("text on yellow = %v, want black", on)
	}
	_, on, _, _ = deriveAccent(accentByID("blue").Base, darkPalette)
	if on != (color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}) {
		t.Fatalf("text on blue = %v, want white", on)
	}
}

// restoreColours puts the default (dark, blue) colours back for the tests
// that follow: the colour vars are package-wide.
func restoreColours(t *testing.T) {
	t.Cleanup(func() { setColours(darkPalette, accentByID("blue").Base) })
}

func TestAppearance_SystemFollowsOS(t *testing.T) {
	restoreColours(t)
	u, _ := newTestUI(t, newFakeAccount(2))
	u.d.Appearance = func(context.Context) appearance.Info { return appearance.Info{Scheme: appearance.Light} }
	u.Start()
	u.Drain()
	frame(u, 800, 600)
	if colBg != lightPalette.Bg || colText != lightPalette.Text {
		t.Fatalf("system light: bg %v text %v", colBg, colText)
	}
	u.d.Settings.Appearance = "dark"
	frame(u, 800, 600)
	if colBg != darkPalette.Bg {
		t.Fatalf("forced dark: bg %v", colBg)
	}
}

func TestAccent_SystemUsesOSAccent(t *testing.T) {
	restoreColours(t)
	osAccent := color.NRGBA{0x3D, 0xAE, 0xE9, 0xFF}
	u, _ := newTestUI(t, newFakeAccount(2))
	u.d.Appearance = func(context.Context) appearance.Info {
		return appearance.Info{Scheme: appearance.Dark, Accent: osAccent, HasAccent: true}
	}
	u.Start()
	u.Drain()
	frame(u, 800, 600)
	want, _, _, _ := deriveAccent(osAccent, darkPalette)
	if colAccent != want {
		t.Fatalf("system accent: %v, want %v", colAccent, want)
	}
	u.d.Settings.Accent = "purple"
	frame(u, 800, 600)
	want, _, _, _ = deriveAccent(accentByID("purple").Base, darkPalette)
	if colAccent != want {
		t.Fatalf("purple: %v, want %v", colAccent, want)
	}
}

func TestAccent_NoDetectionIsBlue(t *testing.T) {
	restoreColours(t)
	u, _ := newTestUI(t, newFakeAccount(2))
	frame(u, 800, 600)
	want, _, _, _ := deriveAccent(accentByID("blue").Base, darkPalette)
	if colAccent != want || colBg != darkPalette.Bg {
		t.Fatalf("defaults: accent %v bg %v", colAccent, colBg)
	}
}

func TestAppearance_RecheckedEvery15s(t *testing.T) {
	restoreColours(t)
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local)
	u, _ := newTestUI(t, newFakeAccount(2))
	u.d.Now = func() time.Time { return now }
	calls := 0
	u.d.Appearance = func(context.Context) appearance.Info {
		calls++
		return appearance.Info{Scheme: appearance.Light}
	}
	u.Start()
	u.Drain()
	frame(u, 800, 600)
	u.Drain()
	if calls != 1 {
		t.Fatalf("calls after start = %d", calls)
	}
	now = now.Add(14 * time.Second)
	frame(u, 800, 600)
	u.Drain()
	if calls != 1 {
		t.Fatalf("calls after 14 s = %d", calls)
	}
	now = now.Add(2 * time.Second)
	frame(u, 800, 600)
	u.Drain()
	if calls != 2 {
		t.Fatalf("calls after 16 s = %d", calls)
	}
}

func TestSettings_AppearanceValidated(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(p, []byte(`{"appearance":"neon","accent":"x"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := LoadSettings(p)
	if s.Appearance != "" || s.Accent != "" {
		t.Fatalf("appearance %q accent %q", s.Appearance, s.Accent)
	}
	if err := os.WriteFile(p, []byte(`{"appearance":"light","accent":"teal","reduceTransparency":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s = LoadSettings(p)
	if s.Appearance != "light" || s.Accent != "teal" || !s.ReduceTransparency {
		t.Fatalf("valid values lost: %+v", s)
	}
}
