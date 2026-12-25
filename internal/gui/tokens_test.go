package gui

import (
	"image/color"
	"os"
	"strings"
	"testing"

	"gioui.org/unit"
)

func TestTokens_TextContrast(t *testing.T) {
	surfaces := []color.NRGBA{colBg, colSurface1, colSurface2, colSurface3, colSurface4}
	for name, c := range map[string]color.NRGBA{"text": colText, "textMuted": colTextMuted, "accent": colAccent, "error": colError} {
		for _, s := range surfaces {
			if r := contrast(c, s); r < 4.5 {
				t.Errorf("%s on %v = %.2f, want ≥ 4.5", name, s, r)
			}
		}
	}
	if r := contrast(colOnAccent, colAccent); r < 4.5 {
		t.Errorf("onAccent on accent = %.2f", r)
	}
}

func TestTokens_NonTextContrast(t *testing.T) {
	for name, c := range map[string]color.NRGBA{"outlineStrong": colOutlineStrong, "focus": colFocus, "live": colLive, "warn": colWarn, "offline": colOffline, "person": colPerson} {
		for _, s := range []color.NRGBA{colBg, colSurface1, colSurface2, colSurface3, colSurface4} {
			if r := contrast(c, s); r < 3 {
				t.Errorf("%s on %v = %.2f, want ≥ 3", name, s, r)
			}
		}
	}
}

func TestTokens_TextOverScrim(t *testing.T) { // 80 % black over a white picture
	over := color.NRGBA{R: 51, G: 51, B: 51, A: 255}
	if r := contrast(colTextMuted, over); r < 4.5 {
		t.Fatalf("muted text over scrim = %.2f", r)
	}
	if scrimAlpha != 0.80 {
		t.Fatalf("scrimAlpha = %v", scrimAlpha)
	}
}

func TestWidthClass(t *testing.T) {
	for w, want := range map[unit.Dp]WidthClass{359: WCompact, 599: WCompact, 600: WMedium, 839: WMedium, 840: WExpanded, 1199: WExpanded, 1200: WLarge, 1599: WLarge, 1600: WXLarge, 3840: WXLarge} {
		if got := widthClass(w); got != want {
			t.Errorf("widthClass(%v) = %v, want %v", w, got, want)
		}
	}
}

func TestTileColumns(t *testing.T) {
	for w, want := range map[unit.Dp]int{300: 1, 560: 2, 1200: 4, 1680: 6, 3840: 6} {
		if got := tileColumns(w); got != want {
			t.Errorf("tileColumns(%v) = %d, want %d", w, got, want)
		}
	}
}

func TestTheme_SystemFontsFirst(t *testing.T) {
	if th := newTheme(); th.Face != uiTypeface || !strings.HasSuffix(string(uiTypeface), ", Go") || !strings.HasPrefix(string(uiTypeface), "Segoe UI Variable Text, ") {
		t.Fatalf("face %q", th.Face)
	}
}

func TestTextScale_Applied(t *testing.T) {
	u, _, _ := signedInUI(t, 2)
	u.d.Settings.TextScale = 1.5
	if got := u.scaled(unit.Metric{PxPerDp: 2, PxPerSp: 2}).PxPerSp; got != 3 {
		t.Fatalf("PxPerSp = %v, want 3", got)
	}
	u.d.Settings.TextScale = 0 // not set: 100 %
	if got := u.scaled(unit.Metric{PxPerDp: 2, PxPerSp: 2}).PxPerSp; got != 2 {
		t.Fatalf("PxPerSp = %v, want 2", got)
	}
}

func TestSettings_TextScaleValidated(t *testing.T) {
	for _, bad := range []string{`{"textScale":3}`, `{"textScale":0.5}`} {
		p := t.TempDir() + "/s.json"
		writeFile(t, p, bad)
		if s := LoadSettings(p); s.TextScale != 0 {
			t.Errorf("%s → %v, want 0", bad, s.TextScale)
		}
	}
	p := t.TempDir() + "/s.json"
	writeFile(t, p, `{"textScale":1.25}`)
	if s := LoadSettings(p); s.TextScale != 1.25 {
		t.Errorf("1.25 → %v", s.TextScale)
	}
}

func writeFile(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}
