package appearance

import (
	"image/color"
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	schemeRe = regexp.MustCompile(`^(?:v u ([0-9]+)|\(<{1,2}uint32 ([0-9]+)>{1,2},\))$`)
	numRe    = regexp.MustCompile(`-?[0-9]*\.?[0-9]+(?:[eE][-+]?[0-9]+)?`)
)

// parsePortalScheme reads the XDG portal's org.freedesktop.appearance
// color-scheme as printed by busctl ("v u 1") or gdbus ("(<<uint32 1>>,)"):
// 1 prefers dark, 2 prefers light, anything else is no preference.
func parsePortalScheme(out string) Scheme {
	m := schemeRe.FindStringSubmatch(strings.TrimSpace(out))
	if m == nil {
		return Unknown
	}
	n, err := strconv.Atoi(m[1] + m[2])
	if err != nil {
		return Unknown
	}
	switch n {
	case 1:
		return Dark
	case 2:
		return Light
	}
	return Unknown
}

// parsePortalAccent reads the portal's accent-color, three doubles in
// 0..1, as printed by busctl ("v (ddd) r g b") or gdbus ("(<(r, g, b)>,)").
func parsePortalAccent(out string) (color.NRGBA, bool) {
	s := strings.TrimSpace(out)
	switch {
	case strings.HasPrefix(s, "v (ddd)"):
		s = strings.TrimPrefix(s, "v (ddd)")
	case strings.HasPrefix(s, "(<"):
	default:
		return color.NRGBA{}, false
	}
	nums := numRe.FindAllString(s, -1)
	if len(nums) != 3 {
		return color.NRGBA{}, false
	}
	var c [3]uint8
	for i, n := range nums {
		v, err := strconv.ParseFloat(n, 64)
		if err != nil || v < 0 || v > 1 || math.IsNaN(v) {
			return color.NRGBA{}, false
		}
		c[i] = uint8(math.Round(v * 255))
	}
	return color.NRGBA{R: c[0], G: c[1], B: c[2], A: 0xFF}, true
}

// parseMacStyle reads `defaults read -g AppleInterfaceStyle`: "Dark" in
// dark mode; in light mode the key doesn't exist (an error).
func parseMacStyle(out string, err error) Scheme {
	if err == nil && strings.TrimSpace(out) == "Dark" {
		return Dark
	}
	return Light
}

// macAccent maps AppleAccentColor to the system colour it names; a missing
// key is the default (multicolour) accent, reported as none.
func macAccent(n int, present bool) (color.NRGBA, bool) {
	if !present {
		return color.NRGBA{}, false
	}
	c, ok := map[int]uint32{
		-1: 0x8E8E93, // graphite
		0:  0xFF453A, // red
		1:  0xFF9F0A, // orange
		2:  0xFFD60A, // yellow
		3:  0x32D74B, // green
		4:  0x0A84FF, // blue
		5:  0xBF5AF2, // purple
		6:  0xFF375F, // pink
	}[n]
	if !ok {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xFF}, true
}

// windowsAccent converts DWM's AccentColor (0xAABBGGRR) to a colour.
func windowsAccent(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16), A: 0xFF}
}

// windowsScheme maps AppsUseLightTheme.
func windowsScheme(v uint32) Scheme {
	if v == 0 {
		return Dark
	}
	return Light
}
