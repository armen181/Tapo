package appearance

import (
	"context"
	"errors"
	"image/color"
	"runtime"
	"testing"
	"time"
)

func near(a, b color.NRGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) <= 1 && int(y)-int(x) <= 1 }
	return d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B) && a.A == b.A
}

func TestParsePortalScheme(t *testing.T) {
	for out, want := range map[string]Scheme{
		"v u 1\n":           Dark,
		"v u 2":             Light,
		"v u 0":             Unknown,
		"(<<uint32 1>>,)\n": Dark,
		"(<<uint32 2>>,)":   Light,
		"(<uint32 1>,)":     Dark,
	} {
		if got := parsePortalScheme(out); got != want {
			t.Errorf("parsePortalScheme(%q) = %v, want %v", out, got, want)
		}
	}
}

func TestParsePortalAccent(t *testing.T) {
	want := color.NRGBA{0x3D, 0xAE, 0xE9, 0xFF}
	for _, out := range []string{
		"v (ddd) 0.239216 0.682353 0.913725\n",
		"(<(0.2392, 0.6823, 0.9137)>,)\n",
		"(<<(0.239216, 0.682353, 0.913725)>>,)",
	} {
		c, ok := parsePortalAccent(out)
		if !ok || !near(c, want) {
			t.Errorf("parsePortalAccent(%q) = %v %v, want %v", out, c, ok, want)
		}
	}
	for _, out := range []string{"v (ddd) 1.5 0.2 0.3", "v (ddd) -1 -1 -1", "v (ddd) 0.2 0.3"} {
		if _, ok := parsePortalAccent(out); ok {
			t.Errorf("parsePortalAccent(%q) accepted", out)
		}
	}
}

func TestParseMacStyle(t *testing.T) {
	if got := parseMacStyle("Dark\n", nil); got != Dark {
		t.Errorf("Dark → %v", got)
	}
	if got := parseMacStyle("", errors.New("The domain/default pair of (kCFPreferencesAnyApplication, AppleInterfaceStyle) does not exist")); got != Light {
		t.Errorf("missing key → %v", got)
	}
}

func TestMacAccent(t *testing.T) {
	for n, want := range map[int]color.NRGBA{
		4:  {0x0A, 0x84, 0xFF, 0xFF},
		3:  {0x32, 0xD7, 0x4B, 0xFF},
		-1: {0x8E, 0x8E, 0x93, 0xFF},
	} {
		c, ok := macAccent(n, true)
		if !ok || c != want {
			t.Errorf("macAccent(%d) = %v %v, want %v", n, c, ok, want)
		}
	}
	if _, ok := macAccent(0, false); ok {
		t.Error("a missing AppleAccentColor gave an accent")
	}
	if _, ok := macAccent(42, true); ok {
		t.Error("an unknown AppleAccentColor gave an accent")
	}
}

func TestWindowsAccent(t *testing.T) {
	if c := windowsAccent(0xFFD77800); c != (color.NRGBA{0x00, 0x78, 0xD7, 0xFF}) {
		t.Errorf("windowsAccent = %v", c)
	}
	if windowsScheme(0) != Dark || windowsScheme(1) != Light {
		t.Error("windowsScheme")
	}
}

func TestParse_Garbage(t *testing.T) {
	junk := []string{"", "\x00\xff\xfe", "v u", "v u x", "(<<uint32 >>,)", "v (ddd) a b c", "((((", "v u 99999999999999999999"}
	for _, s := range junk {
		if got := parsePortalScheme(s); got != Unknown {
			t.Errorf("parsePortalScheme(%q) = %v", s, got)
		}
		if _, ok := parsePortalAccent(s); ok {
			t.Errorf("parsePortalAccent(%q) accepted", s)
		}
	}
	if got := parseMacStyle("\x00junk", nil); got != Light {
		t.Errorf("parseMacStyle(junk) = %v", got)
	}
}

func TestDetect_TimeoutFallsBack(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reads the registry, not helper programs")
	}
	old := runCmd
	t.Cleanup(func() { runCmd = old })
	runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(10 * time.Second):
			return "v u 1", nil
		}
	}
	start := time.Now()
	info := Detect(context.Background())
	if d := time.Since(start); d > 2100*time.Millisecond {
		t.Fatalf("Detect took %v", d)
	}
	if info.Scheme != Unknown || info.HasAccent {
		t.Fatalf("Detect after timeouts = %+v", info)
	}
}
