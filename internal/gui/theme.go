// Package gui is the Tapo Viewer desktop app, built with Gio.
package gui

import (
	"image/color"

	"gioui.org/font/gofont"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"golang.org/x/exp/shiny/materialdesign/icons"
)

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xFF}
}

// Colours (spec "GUI").
var (
	colBg           = rgb(0x0F1115)
	colSurface      = rgb(0x1A1D21)
	colSurfaceHover = rgb(0x242830)
	colBorder       = rgb(0x2C313A)
	colAccent       = rgb(0x00B8A9)
	colOnAccent     = rgb(0x00201D)
	colText         = rgb(0xE6E6E6)
	colTextDim      = rgb(0x9AA0A6)
	colError        = rgb(0xFF6B6B)
	colBlack        = rgb(0x000000)
	colScrim        = color.NRGBA{A: 0x99}
)

const radius = unit.Dp(12)

func newTheme() *material.Theme {
	th := material.NewTheme()
	th.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	th.Palette = material.Palette{Bg: colBg, Fg: colText, ContrastBg: colAccent, ContrastFg: colOnAccent}
	th.TextSize = unit.Sp(15)
	return th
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
)

func colorAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}
