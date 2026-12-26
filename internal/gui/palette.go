package gui

import (
	"image/color"
	"math"
	"time"

	"github.com/armen181/Tapo/internal/appearance"
)

// Palette is one appearance's colours (spec "Stage 7b: Palettes").
type Palette struct {
	Bg, Sidebar, Surface, Elevated             color.NRGBA
	Control, ControlHover, ControlPressed      color.NRGBA
	Separator, ControlEdge                     color.NRGBA
	Text, TextSecondary, TextTertiary          color.NRGBA
	Live, Warn, Error, Offline, Person, Motion color.NRGBA
	SelInactive                                color.NRGBA // a selection while the window isn't focused
	Dark                                       bool
}

var darkPalette = Palette{
	Bg: rgb(0x161618), Sidebar: rgb(0x232326), Surface: rgb(0x1F1F22), Elevated: rgb(0x2A2A2D),
	Control: rgb(0x313135), ControlHover: rgb(0x3A3A3F), ControlPressed: rgb(0x45454A),
	Separator: rgb(0x323236), ControlEdge: rgb(0x7C7C84),
	Text: rgb(0xF5F5F7), TextSecondary: rgb(0xA1A1A8), TextTertiary: rgb(0x6C6C72),
	Live: rgb(0x30D158), Warn: rgb(0xFFD60A), Error: rgb(0xFF7E76), Offline: rgb(0x98989D),
	Person: rgb(0xFF9F0A), Motion: rgb(0x64D2FF),
	SelInactive: rgb(0x3A3A3C),
	Dark:        true,
}

var lightPalette = Palette{
	Bg: rgb(0xF2F2F5), Sidebar: rgb(0xE6E6EB), Surface: rgb(0xFFFFFF), Elevated: rgb(0xFFFFFF),
	Control: rgb(0xE4E4E9), ControlHover: rgb(0xDADADF), ControlPressed: rgb(0xCFCFD5),
	Separator: rgb(0xDCDCE1), ControlEdge: rgb(0x8A8A92),
	Text: rgb(0x1D1D1F), TextSecondary: rgb(0x636368), TextTertiary: rgb(0xA1A1A6),
	Live: rgb(0x1A7F37), Warn: rgb(0x946B00), Error: rgb(0xC00013), Offline: rgb(0x6E6E73),
	Person: rgb(0xA85A00), Motion: rgb(0x0071A4),
	SelInactive: rgb(0xDCDCE0),
}

// Accent is one accent colour choice.
type Accent struct {
	ID, Name string
	Base     color.NRGBA
}

// accents are the named choices, in the order Preferences shows them
// ("System" — the OS accent, else Blue — comes first there).
var accents = []Accent{
	{"blue", "Blue", rgb(0x0A84FF)},
	{"purple", "Purple", rgb(0xBF5AF2)},
	{"pink", "Pink", rgb(0xFF375F)},
	{"red", "Red", rgb(0xFF453A)},
	{"orange", "Orange", rgb(0xFF9F0A)},
	{"yellow", "Yellow", rgb(0xFFD60A)},
	{"green", "Green", rgb(0x32D74B)},
	{"teal", "Teal", rgb(0x2CC5B5)},
	{"graphite", "Graphite", rgb(0x8E8E93)},
}

// accentByID finds an accent; unknown IDs give Blue.
func accentByID(id string) Accent {
	for _, a := range accents {
		if a.ID == id {
			return a
		}
	}
	return accents[0]
}

func validAccent(id string) bool {
	for _, a := range accents {
		if a.ID == id {
			return true
		}
	}
	return false
}

// deriveAccent turns an accent into the colours the UI paints with:
// fill (buttons, selection) with its text, text (links, tinted icons) and
// focus (the keyboard ring). Every pair meets WCAG AA on p.
func deriveAccent(base color.NRGBA, p Palette) (fill, onFill, text, focus color.NRGBA) {
	white := color.NRGBA{0xFF, 0xFF, 0xFF, 0xFF}
	black := color.NRGBA{A: 0xFF}
	h, s, l := toHSL(base)

	// White text, darkening the fill — unless that takes more than 18 %
	// lightness (yellow, orange and green would turn olive and brown): then
	// black text on the colour.
	fill, onFill = base, white
	for dl := 0.0; contrast(white, fill) < 4.5 && dl < 0.18; {
		dl += 0.01
		fill = fromHSL(h, s, l-dl)
	}
	if contrast(white, fill) < 4.5 {
		fill, onFill = base, black
		for dl := 0.0; contrast(black, fill) < 4.5 && l+dl < 1; {
			dl += 0.01
			fill = fromHSL(h, s, l+dl)
		}
	}

	worst := func(c color.NRGBA) float64 {
		m := math.Inf(1)
		for _, sf := range []color.NRGBA{p.Bg, p.Sidebar, p.Surface, p.Elevated} {
			m = math.Min(m, contrast(c, sf))
		}
		return m
	}
	text, tl := base, l
	for i := 0; worst(text) < 4.5 && i < 100; i++ {
		if p.Dark {
			tl = math.Min(1, tl+0.01)
		} else {
			tl = math.Max(0, tl-0.01)
		}
		text = fromHSL(h, s, tl)
	}
	focus = colorAlpha(text, 191)
	return
}

func toHSL(c color.NRGBA) (h, s, l float64) {
	r, g, b := float64(c.R)/255, float64(c.G)/255, float64(c.B)/255
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6
		}
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	return h / 6, s, l
}

func fromHSL(h, s, l float64) color.NRGBA {
	l = math.Max(0, math.Min(1, l))
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return color.NRGBA{v, v, v, 0xFF}
	}
	q := l * (1 + s)
	if l >= 0.5 {
		q = l + s - l*s
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	ch := func(v float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return color.NRGBA{ch(hue(h + 1.0/3)), ch(hue(h)), ch(hue(h - 1.0/3)), 0xFF}
}

// curPalette is the palette painted with this frame.
var curPalette = darkPalette

// setColours points the package colour vars at one palette and accent
// (UI goroutine; once per frame at most, when something changed).
func setColours(p Palette, accent color.NRGBA) {
	curPalette = p
	colBg, colSidebar, colSurface, colElevated = p.Bg, p.Sidebar, p.Surface, p.Elevated
	colControl, colControlHover, colControlPressed = p.Control, p.ControlHover, p.ControlPressed
	colSeparator, colControlEdge = p.Separator, p.ControlEdge
	colText, colTextSecondary, colTextTertiary = p.Text, p.TextSecondary, p.TextTertiary
	colLive, colWarn, colError, colOffline, colPerson, colMotion = p.Live, p.Warn, p.Error, p.Offline, p.Person, p.Motion
	colAccent, colOnAccent, colAccentText, colFocus = deriveAccent(accent, p)
}

func init() { setColours(darkPalette, accents[0].Base) }

// lookKey is what the colours were last derived from.
type lookKey struct {
	dark   bool
	accent color.NRGBA
}

// appearanceEvery is how often the system's appearance is read again.
const appearanceEvery = 15 * time.Second

// applyAppearance sets this frame's colours from Settings.Appearance and
// Settings.Accent, falling back to what the system reported.
func (u *UI) applyAppearance() {
	if u.d.Appearance != nil && !u.lookChecking && u.d.Now().Sub(u.lookCheckedAt) >= appearanceEvery {
		u.checkAppearance()
	}
	st := u.d.Settings
	dark := u.osLook.Scheme != appearance.Light
	if u.osLook.Scheme == appearance.Unknown && st.LastScheme == "light" {
		dark = false // until the system answers: what it said last time (no dark flash)
	}
	switch st.Appearance {
	case "light":
		dark = false
	case "dark":
		dark = true
	}
	accent := accents[0].Base
	switch {
	case st.Accent != "":
		accent = accentByID(st.Accent).Base
	case u.osLook.HasAccent:
		accent = u.osLook.Accent
	}
	k := lookKey{dark, accent}
	if u.look == k && u.lookSet && curPalette.Dark == dark {
		return
	}
	u.look, u.lookSet = k, true
	p := lightPalette
	if dark {
		p = darkPalette
	}
	setColours(p, accent)
	u.th.Palette = themePalette()
}

// checkAppearance reads the system's appearance in the background.
func (u *UI) checkAppearance() {
	if u.d.Appearance == nil || u.lookChecking {
		return
	}
	u.lookChecking, u.lookCheckedAt = true, u.d.Now()
	detect := u.d.Appearance
	ctx := u.stopCtx
	u.run(func() func() {
		info := detect(ctx)
		return func() {
			u.lookChecking = false
			u.osLook = info
			last := map[appearance.Scheme]string{appearance.Dark: "dark", appearance.Light: "light"}[info.Scheme]
			if last != "" && last != u.d.Settings.LastScheme {
				u.d.Settings.LastScheme = last
				u.saveSettings()
			}
		}
	})
}

// onVideo is a colour for drawing on video glass or videoTint, which are
// dark in both appearances: a current-palette colour's dark twin.
func onVideo(c color.NRGBA) color.NRGBA {
	p, d := curPalette, darkPalette
	for _, pair := range [...][2]color.NRGBA{
		{p.Live, d.Live}, {p.Warn, d.Warn}, {p.Error, d.Error}, {p.Offline, d.Offline},
		{p.Person, d.Person}, {p.Motion, d.Motion},
		{p.Text, d.Text}, {p.TextSecondary, d.TextSecondary}, {p.TextTertiary, d.TextTertiary},
	} {
		if c == pair[0] {
			return pair[1]
		}
	}
	return c
}
