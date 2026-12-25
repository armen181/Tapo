package gui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/video"
)

const overlayHide = 3 * time.Second // controls hide after this without movement

// overlayVisible: the controls show unless the video is playing and the
// pointer hasn't moved over it for overlayHide.
func (u *UI) overlayVisible(now time.Time) bool {
	if u.camFeed == nil || u.camFeed.Status().State != video.Playing {
		return true
	}
	if u.ptzHeld() || u.cam.volume.Dragging() {
		return true // never hide controls under a held arrow or a dragged slider
	}
	return now.Sub(u.cam.lastMove) < overlayHide
}

// pointerMoved brings the controls back.
func (u *UI) pointerMoved() {
	u.cam.lastMove = u.d.Now()
	u.redraw()
}

// onVideoClicks: a click shows the controls, a double click toggles fullscreen.
func (u *UI) onVideoClicks(n int) {
	u.pointerMoved()
	if n == 2 {
		u.setFullscreen(!u.fullscreen)
	}
}

// setWindowMode follows the window's real mode (the window manager may
// enter or leave fullscreen by itself) without asking the window again.
func (u *UI) setWindowMode(fullscreen bool) {
	if u.fullscreen != fullscreen {
		u.fullscreen = fullscreen
		if fullscreen {
			u.cam.drawerOpen = false
		}
		u.redraw()
	}
}

// toggleQuality switches the camera view between HD and SD and remembers it.
func (u *UI) toggleQuality() {
	d, ok := u.device(u.cameraID)
	if !ok || u.screen != ScreenCamera {
		return
	}
	q := relay.QualitySD
	if u.cameraQuality(d.DeviceID) == relay.QualitySD {
		q = relay.QualityHD
	}
	u.releaseCamFeedNow()
	u.stopListening()
	if u.d.Settings.Quality == nil {
		u.d.Settings.Quality = map[string]string{}
	}
	u.d.Settings.Quality[d.DeviceID] = string(q)
	u.acquireCamFeed()
	u.saveSettings()
	u.redraw()
}

// saveSettings writes a copy of the settings in the background; a slower,
// older save never overwrites a newer one.
func (u *UI) saveSettings() {
	s := u.d.Settings.clone()
	u.saveGen++
	gen := u.saveGen
	u.run(func() func() {
		u.saveMu.Lock()
		defer u.saveMu.Unlock()
		if gen > u.savedGen {
			_ = s.Save()
			u.savedGen = gen
		}
		return nil
	})
}

// handleVideoInput tracks pointer movement over the video area (the clip
// area pushed by the caller) and its clicks.
func (u *UI) handleVideoInput(gtx layout.Context, size image.Point) {
	event.Op(gtx.Ops, &u.cam.hoverTag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.cam.hoverTag, Kinds: pointer.Move | pointer.Enter})
		if !ok {
			break
		}
		if _, ok := ev.(pointer.Event); ok {
			u.pointerMoved()
		}
	}
	for {
		e, ok := u.cam.videoClick.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			u.onVideoClicks(e.NumClicks)
		}
	}
	// The click area is a sibling of the controls, so clicks on buttons
	// never count as clicks on the video.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	u.cam.videoClick.Add(gtx.Ops)
	area.Pop()
}

// layoutControls is the bar over the bottom of the video: quality on the
// left; Snapshot, Info and Fullscreen on the right.
func (u *UI) layoutControls(gtx layout.Context) {
	if u.cam.quality.Clicked(gtx) {
		u.toggleQuality()
	}
	if u.cam.snap.Clicked(gtx) {
		u.snapshot()
	}
	if u.cam.info.Clicked(gtx) {
		u.toggleInfo()
	}
	if u.cam.full.Clicked(gtx) {
		u.setFullscreen(!u.fullscreen)
	}
	if u.cam.listenBtn.Clicked(gtx) {
		u.toggleListen()
	}
	if u.cam.volume.Update(gtx) {
		u.applyVolume(float64(u.cam.volume.Value)) // saved when the drag ends
	}
	if u.cam.volDragging && !u.cam.volume.Dragging() {
		u.saveSettings()
	}
	u.cam.volDragging = u.cam.volume.Dragging()
	size := gtx.Constraints.Max
	if u.ptzVisible() {
		u.layoutPTZ(gtx)
	}
	top := size.Y - gtx.Dp(96)
	paint.LinearGradientOp{
		Stop1: f32.Pt(0, float32(top)), Color1: color.NRGBA{},
		Stop2: f32.Pt(0, float32(size.Y)), Color2: colorAlpha(colBlack, 180),
	}.Add(gtx.Ops)
	g := clip.Rect{Min: image.Pt(0, top), Max: size}.Push(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	g.Pop()

	rowH := gtx.Dp(40)
	defer op.Offset(image.Pt(0, size.Y-rowH-gtx.Dp(12))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, rowH)}
	fullIcon := icFullscreen
	if u.fullscreen {
		fullIcon = icFullscreenExit
	}
	q := u.cameraQuality(u.cameraID)
	layout.Inset{Left: 16, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.qualityPill(gtx, qualityLabel(q))
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !u.cam.listening {
					return layout.Dimensions{}
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(110), gtx.Dp(32)))
				if !u.cam.volume.Dragging() {
					u.cam.volume.Value = float32(u.d.Settings.Volume())
				}
				sl := material.Slider(u.th, &u.cam.volume)
				sl.Color = colAccent
				return sl.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.d.Listen == nil {
					return layout.Dimensions{}
				}
				ic := icVolumeOff
				if u.cam.listening {
					ic = icVolumeUp
				}
				return iconButton(gtx, &u.cam.listenBtn, ic, colText, 22)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return iconButton(gtx, &u.cam.snap, icSnapshot, colText, 22)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return iconButton(gtx, &u.cam.info, icInfo, colText, 22)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return iconButton(gtx, &u.cam.full, fullIcon, colText, 22)
			}),
		)
	})
}

// qualityPill shows the quality; clicking switches it.
func (u *UI) qualityPill(gtx layout.Context, label string) layout.Dimensions {
	return u.cam.quality.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		bg := colorAlpha(colText, 40)
		if u.cam.quality.Hovered() {
			bg = colorAlpha(colText, 70)
		}
		return panel(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(unit.Sp(13), colText, label)
				l.Font.Weight = font.Bold
				return l.Layout(gtx)
			})
		})
	})
}

// toggleInfo opens (on the Info tab) or closes the camera panel.
func (u *UI) toggleInfo() {
	u.cam.infoOpen = !u.cam.infoOpen
	if u.cam.infoOpen {
		u.cam.panelTab = 0
	}
}
