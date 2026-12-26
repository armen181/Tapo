// Package gui is the Tapo Viewer desktop app, built with Gio.
package gui

import (
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

// Colour tokens (spec "Stage 7b: Palettes"): set from the palette and
// accent in use by setColours (palette.go); black is only used behind video.
var (
	colBg, colSidebar, colSurface, colElevated      color.NRGBA
	colControl, colControlHover, colControlPressed  color.NRGBA
	colSeparator, colControlEdge                    color.NRGBA
	colText, colTextSecondary, colTextTertiary      color.NRGBA
	colAccent, colOnAccent, colAccentText, colFocus color.NRGBA // accent fill, its text, tinted text, focus ring
	colLive, colWarn, colError, colOffline          color.NRGBA
	colPerson, colMotion                            color.NRGBA
	colBlack                                        = rgb(0x000000) // behind video
	colBadge                                        = rgb(0xD70015) // count badges (white text ≥ 4.5:1)
	colDangerFill                                   = rgb(0xD70015) // a destructive alert\'s default button
	colScrim                                        = color.NRGBA{A: 0x99}
)

// TypeStyle is one step of the type scale.
type TypeStyle struct {
	Size, Line unit.Sp
	Weight     font.Weight
}

// The type scale (size/line, weight).
var (
	tsLargeTitle = TypeStyle{26, 32, font.Bold}
	tsTitle      = TypeStyle{17, 22, font.SemiBold}
	tsHeadline   = TypeStyle{15, 20, font.SemiBold}
	tsBody       = TypeStyle{14, 20, font.Normal}
	tsCallout    = TypeStyle{13, 18, font.Medium}
	tsCaption    = TypeStyle{12, 16, font.Normal}
	tsSmall      = TypeStyle{11, 14, font.SemiBold}
)

// Spacing (4 dp grid) and corner radii.
const (
	gap1  unit.Dp = 4
	gap2  unit.Dp = 8
	gap3  unit.Dp = 12
	gap4  unit.Dp = 16
	gap5  unit.Dp = 20
	gap6  unit.Dp = 24
	gap8  unit.Dp = 32
	gap12 unit.Dp = 48

	rControl unit.Dp = 8
	rButton  unit.Dp = 10 // rows, hover fills
	rField   unit.Dp = 10 // text fields
	rCard    unit.Dp = 12 // cards
	rGroup   unit.Dp = 12 // grouped rows, tiles
	rPanel   unit.Dp = 16 // floating panels: sidebar, inspector, menus, dialogs
)

// uiTypeface is each system's own UI font, with the bundled Go font last
// (Gio loads the system fonts). Only TrueType families are listed: Gio
// draws nothing for CFF2 fonts (Cantarell's variable OTF showed no text),
// so OTF-only families (SF Pro, Inter, Cantarell) are left out.
const uiTypeface font.Typeface = "Segoe UI, Helvetica Neue, Noto Sans, Go"

// textScales are the Text size choices (1 = 100 %).
var textScales = []float64{0.9, 1, 1.1, 1.25, 1.5}

func validTextScale(s float64) bool {
	for _, v := range textScales {
		if v == s {
			return true
		}
	}
	return false
}

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xFF}
}

func colorAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// contrast is the WCAG contrast ratio of two opaque colours (1 to 21).
func contrast(a, b color.NRGBA) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c color.NRGBA) float64 {
	ch := func(v uint8) float64 {
		x := float64(v) / 255
		if x <= 0.03928 {
			return x / 12.92
		}
		return math.Pow((x+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(c.R) + 0.7152*ch(c.G) + 0.0722*ch(c.B)
}

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.Palette = themePalette()
	th.Face = uiTypeface
	th.TextSize = tsBody.Size
	return th
}

// themePalette is the material theme's palette for the colours in use.
func themePalette() material.Palette {
	return material.Palette{Bg: colBg, Fg: colText, ContrastBg: colAccent, ContrastFg: colOnAccent}
}

// text is a label in one of the type styles.
func (u *UI) text(ts TypeStyle, c color.NRGBA, s string) material.LabelStyle {
	if u.recordTexts {
		u.lastTexts = append(u.lastTexts, s)
	}
	l := material.Label(u.th, ts.Size, s)
	l.Color = c
	l.Font.Weight = ts.Weight
	l.LineHeight = ts.Line
	l.MaxLines = 1
	return l
}

// scaled applies the Text size setting to a metric.
func (u *UI) scaled(m unit.Metric) unit.Metric {
	if s := u.d.Settings.TextScale; s > 0 {
		m.PxPerSp *= float32(s)
	}
	return m
}

// centredText is text centred on its lines, up to three of them.
func (u *UI) centredText(ts TypeStyle, c color.NRGBA, s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		l := u.text(ts, c, s)
		l.Alignment, l.MaxLines = text.Middle, 3
		return l.Layout(gtx)
	}
}
