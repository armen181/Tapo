// Package gui is the Tapo Viewer desktop app, built with Gio.
package gui

import (
	"image/color"
	"math"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

// Design tokens (spec "Stage 7: GUI redesign — Design system"). Elevation is
// shown by tone; black is only used behind video.
var (
	colBg            = rgb(0x0E1013) // window background
	colSurface1      = rgb(0x15181D) // rail, panels, sheets
	colSurface2      = rgb(0x1B1F25) // cards, tiles, rows
	colSurface3      = rgb(0x232830) // hover, inputs, menus, dialogs
	colSurface4      = rgb(0x2C323C) // pressed, selected
	colOutline       = rgb(0x2F3540) // hairlines, dividers
	colOutlineStrong = rgb(0x7A8494) // control edges (≥ 3:1 on surfaces)
	colText          = rgb(0xECEEF1) // primary text
	colTextMuted     = rgb(0xA7AFBB) // secondary text
	colTextFaint     = rgb(0x6F7785) // disabled only, never information
	colAccent        = rgb(0x2CC5B5) // primary actions, selection
	colOnAccent      = rgb(0x00201D) // text on accent
	colFocus         = rgb(0x8FEDE2) // keyboard focus ring
	colLive          = rgb(0x3FCF8E) // Live, online
	colWarn          = rgb(0xF2B544) // Connecting, motion events
	colError         = rgb(0xFF6B6B) // errors, failures
	colOffline       = rgb(0x8B93A0) // Offline (always with an icon)
	colPerson        = rgb(0xFF8A65) // person events
	colBlack         = rgb(0x000000) // behind video
	colScrim         = color.NRGBA{A: 0x99}
)

// scrimAlpha is the darkest point of the gradient behind text on video: text
// stays ≥ 4.5:1 even over a white picture.
const scrimAlpha = 0.80

// TypeStyle is one step of the type scale.
type TypeStyle struct {
	Size, Line unit.Sp
	Weight     font.Weight
}

// The type scale (size/line, weight).
var (
	tsDisplay  = TypeStyle{28, 34, font.Bold}
	tsTitle    = TypeStyle{20, 26, font.SemiBold}
	tsSubtitle = TypeStyle{16, 22, font.Medium}
	tsBody     = TypeStyle{14, 20, font.Normal}
	tsLabel    = TypeStyle{13, 18, font.Medium}
	tsCaption  = TypeStyle{12, 16, font.Normal}
)

// Spacing (4 dp grid) and corner radii.
const (
	gap1  unit.Dp = 4
	gap2  unit.Dp = 8
	gap3  unit.Dp = 12
	gap4  unit.Dp = 16
	gap6  unit.Dp = 24
	gap8  unit.Dp = 32
	gap12 unit.Dp = 48

	rControl unit.Dp = 8
	rButton  unit.Dp = 12
	rCard    unit.Dp = 16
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
	th.Palette = material.Palette{Bg: colBg, Fg: colText, ContrastBg: colAccent, ContrastFg: colOnAccent}
	th.Face = uiTypeface
	th.TextSize = tsBody.Size
	return th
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

func mustIcon(data []byte) *widget.Icon {
	ic, err := widget.NewIcon(data)
	if err != nil {
		panic(err)
	}
	return ic
}

var (
	icCamera         = mustIcon(icons.AVVideocam)
	icGrid           = mustIcon(icons.ActionViewModule)
	icList           = mustIcon(icons.ActionViewList)
	icBack           = mustIcon(icons.NavigationArrowBack)
	icAccount        = mustIcon(icons.ActionAccountCircle)
	icShow           = mustIcon(icons.ActionVisibility)
	icHide           = mustIcon(icons.ActionVisibilityOff)
	icSnapshot       = mustIcon(icons.ImagePhotoCamera)
	icFullscreen     = mustIcon(icons.NavigationFullscreen)
	icFullscreenExit = mustIcon(icons.NavigationFullscreenExit)
	icWarning        = mustIcon(icons.AlertWarning)
	icExpand         = mustIcon(icons.ActionOpenInNew)
	icDropDown       = mustIcon(icons.NavigationArrowDropDown)
	icLogout         = mustIcon(icons.ActionExitToApp)
	icCheck          = mustIcon(icons.NavigationCheck)
	icRefresh        = mustIcon(icons.NavigationRefresh)
	icInfo           = mustIcon(icons.ActionInfoOutline)
	icTune           = mustIcon(icons.ImageTune)
	icVolumeUp       = mustIcon(icons.AVVolumeUp)
	icBell           = mustIcon(icons.SocialNotifications)
	icPlay           = mustIcon(icons.AVPlayArrow)
	icPause          = mustIcon(icons.AVPause)
	icReplay         = mustIcon(icons.AVReplay)
	icVolumeOff      = mustIcon(icons.AVVolumeOff)
	icChevronLeft    = mustIcon(icons.NavigationChevronLeft)
	icChevronRight   = mustIcon(icons.NavigationChevronRight)
	icChevronUp      = mustIcon(icons.NavigationExpandLess)
	icChevronDown    = mustIcon(icons.NavigationExpandMore)
	icClose          = mustIcon(icons.NavigationClose)
	icSettings       = mustIcon(icons.ActionSettings)
	icLive           = mustIcon(icons.AVVideoLibrary)
	icMore           = mustIcon(icons.NavigationMoreVert)
	icKeyboard       = mustIcon(icons.HardwareKeyboard)
	icPerson         = mustIcon(icons.SocialPerson)
	icMotion         = mustIcon(icons.MapsDirectionsRun)
	icOffline        = mustIcon(icons.NotificationSyncProblem)
	icOnline         = mustIcon(icons.ImageBrightness1)
	icSchedule       = mustIcon(icons.ActionSchedule)
	icPanel          = mustIcon(icons.ActionViewDay)
	icSwap           = mustIcon(icons.ActionSwapHoriz)
	icHelp           = mustIcon(icons.ActionHelpOutline)
	icStop           = mustIcon(icons.AVStop)
	icPrivacy        = mustIcon(icons.ActionVisibilityOff)
)
