package gui

import (
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"tapo-go/internal/relay"
	"tapo-go/internal/video"
)

const overlayHide = 3 * time.Second // controls hide after this without movement

// overlayVisible: the controls show unless the video is playing and the
// pointer hasn't moved over it for overlayHide. They never hide while they
// are in use: a held arrow, a dragged slider, the keyboard focus on them, an
// open menu, or Keep video controls visible.
func (u *UI) overlayVisible(now time.Time) bool {
	if u.camFeed == nil || u.camFeed.Status().State != video.Playing {
		return true
	}
	if u.ptzHeld() || u.cam.volume.Dragging() || u.cam.focusIn && u.kbd || u.menu.owner != nil || u.d.Settings.KeepControls {
		return true
	}
	return now.Sub(u.cam.lastMove) < overlayHide
}

// pointerMoved brings the controls back.
func (u *UI) pointerMoved() {
	u.cam.lastMove = u.d.Now()
	u.redraw()
}

// onVideoClicks: a click shows or hides the controls, a double click
// toggles fullscreen.
func (u *UI) onVideoClicks(n int) {
	if n == 2 {
		u.pointerMoved()
		u.setFullscreen(!u.fullscreen)
		return
	}
	if u.overlayVisible(u.d.Now()) && u.camFeed != nil && u.camFeed.Status().State == video.Playing {
		u.cam.lastMove = u.d.Now().Add(-overlayHide)
		u.redraw()
		return
	}
	u.pointerMoved()
}

// setWindowMode follows the window's real mode (the window manager may
// enter or leave fullscreen by itself) without asking the window again.
func (u *UI) setWindowMode(fullscreen bool) {
	if u.fullscreen != fullscreen {
		u.fullscreen = fullscreen
		if fullscreen {
			u.cam.listOpen = false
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
		ev, ok := gtx.Event(key.FocusFilter{Target: &u.cam.hoverTag})
		if !ok {
			break
		}
		if e, ok := ev.(key.FocusEvent); ok && e.Focus {
			u.pointerMoved() // Tab onto the video shows the controls
		}
	}
	if gtx.Focused(&u.cam.hoverTag) {
		u.cam.focusIn = true
	}
	if u.focusable(gtx, &u.cam.hoverTag) { // an inset ring: the video fills its area
		u.ringTag = &u.cam.hoverTag
		in := gtx.Dp(3)
		r := image.Rectangle{Min: image.Pt(in, in), Max: size.Sub(image.Pt(in, in))}
		paint.FillShape(gtx.Ops, colFocus, clip.Stroke{Path: clip.UniformRRect(r, gtx.Dp(rControl)).Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
	}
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

// layoutControls are the bars over the video: back, name, status, camera
// list and panel at the top; quality, listening, snapshot and fullscreen at
// the bottom; the pan/tilt arrows at the edges.
func (u *UI) layoutControls(gtx layout.Context) {
	c := &u.cam
	if c.back.Clicked(gtx) {
		u.Back()
	}
	if c.snap.Clicked(gtx) {
		u.snapshot()
	}
	if c.panelBtn.Clicked(gtx) {
		u.togglePanel()
	}
	if c.full.Clicked(gtx) {
		u.setFullscreen(!u.fullscreen)
	}
	if c.listenBtn.Clicked(gtx) {
		u.toggleListen()
	}
	size := gtx.Constraints.Max
	// Full strength behind the bars, fading towards the picture.
	scrimBehind(gtx, size.X, 0, gtx.Dp(64), 32, false)
	scrimBehind(gtx, size.X, size.Y-gtx.Dp(64), size.Y, 32, true)
	focus := false
	watch := func(tags ...event.Tag) {
		for _, t := range tags {
			if gtx.Focused(t) {
				focus = true
			}
		}
	}
	// Top bar.
	top := gtx
	top.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, gtx.Dp(56))}
	d, _ := u.device(u.cameraID)
	layout.Inset{Left: gap2, Right: gap2, Top: gap2}.Layout(top, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconBtn(gtx, &c.back, icBack, "Back", IconOpts{OnVideo: true})
			}),
			layout.Rigid(layout.Spacer{Width: gap2}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.text(tsHeadline, colText, d.Name()).Layout),
						layout.Rigid(layout.Spacer{Width: gap2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if st, ok := u.viewStatus(); ok {
								return u.statusChip(gtx, st)
							}
							return layout.Dimensions{}
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tip := "Cameras"
				if u.camListBeside() {
					tip = "Show or hide the camera list"
				}
				return u.iconBtn(gtx, &c.listBtn, icList, tip, IconOpts{OnVideo: true, Toggled: u.camListBeside() && !u.d.Settings.HideCamList})
			}),
			layout.Rigid(layout.Spacer{Width: gap1}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconBtn(gtx, &c.panelBtn, icPanel, "Panel (I)", IconOpts{OnVideo: true, Toggled: c.panelOpen, Side: TipLeft})
			}),
		)
	})
	// Bottom bar.
	rowH := gtx.Dp(48)
	bo := op.Offset(image.Pt(0, size.Y-rowH-gtx.Dp(gap2))).Push(gtx.Ops)
	bot := gtx
	bot.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, rowH)}
	fullIcon, fullTip := icFullscreen, "Fullscreen (F)"
	if u.fullscreen {
		fullIcon, fullTip = icFullscreenExit, "Leave fullscreen (F)"
	}
	q := u.cameraQuality(u.cameraID)
	layout.Inset{Left: gap3, Right: gap2}.Layout(bot, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				sel := 0
				if q == relay.QualitySD {
					sel = 1
				}
				dims, p := u.segmented(gtx, &c.qualitySeg, []string{"HD", "SD"}, nil, sel)
				if p >= 0 && p != sel {
					u.toggleQuality()
				}
				return dims
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !c.listening || size.X < gtx.Dp(480) { // narrow: the volume is in Settings
					return layout.Dimensions{}
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(120), gtx.Dp(32)))
				if !c.volume.Dragging() {
					c.volume.Value = float32(u.d.Settings.Volume())
				}
				dims, changed := u.slider(gtx, &c.volume, "Volume")
				if changed {
					u.applyVolume(float64(c.volume.Value)) // saved when the drag ends
					if !c.volume.Dragging() {
						u.saveSettings()
					}
				}
				watch(&c.volume)
				return dims
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.d.Listen == nil {
					return layout.Dimensions{}
				}
				ic, tip := icVolumeOff, "Listen (M)"
				if c.listening {
					ic, tip = icVolumeUp, "Stop listening (M)"
				}
				return u.iconBtn(gtx, &c.listenBtn, ic, tip, IconOpts{OnVideo: true, Toggled: c.listening, Side: TipAbove})
			}),
			layout.Rigid(layout.Spacer{Width: gap1}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconBtn(gtx, &c.snap, icSnapshot, "Snapshot (S)", IconOpts{OnVideo: true, Side: TipAbove})
			}),
			layout.Rigid(layout.Spacer{Width: gap1}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.iconBtn(gtx, &c.full, fullIcon, fullTip, IconOpts{OnVideo: true, Side: TipAbove})
			}),
		)
	})
	bo.Pop()
	if u.ptzVisible() { // after the bars: Tab follows the visual order
		u.layoutPTZ(gtx)
	}
	if c.volDragging && !c.volume.Dragging() {
		u.saveSettings()
	}
	c.volDragging = c.volume.Dragging()
	watch(&c.back, &c.listBtn, &c.panelBtn, &c.listenBtn, &c.snap, &c.full)
	for i := range c.qualitySeg.btns {
		watch(&c.qualitySeg.btns[i])
	}
	for i := range c.ptz.arrows {
		watch(&c.ptz.arrows[i])
	}
	if focus {
		c.focusIn = true
	}
}

// viewStatus is the camera view's status chip: Live, Connecting… or the
// failure.
func (u *UI) viewStatus() (Status, bool) {
	if u.camFeed == nil {
		return Status{}, false
	}
	switch st := u.camFeed.Status(); st.State {
	case video.Playing:
		return Status{Label: "Live", Icon: icOnline, Color: colLive}, true
	case video.Failed:
		return Status{Label: "Not playing", Icon: icOffline, Color: colError}, true
	}
	return Status{Label: "Connecting…", Icon: icSchedule, Color: colWarn}, true
}
