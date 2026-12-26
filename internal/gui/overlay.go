package gui

import (
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/video"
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
	if u.ptzHeld() || u.cam.volume.Dragging() || u.cam.focusIn && u.kbd || u.menu.open() || u.d.Settings.KeepControls {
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
		if !fullscreen {
			u.ev.full = false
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
	u.cam.zoom.reset() // a different picture: start whole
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
	u.zoomInput(gtx) // first: a pan's release isn't a click
	for {
		e, ok := u.cam.videoClick.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			if e.NumClicks == 1 && u.cam.zoom.panned {
				u.cam.zoom.panned = false
				continue
			}
			u.onVideoClicks(e.NumClicks)
		}
	}
	// The click area is a sibling of the controls, so clicks on buttons
	// never count as clicks on the video.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	u.cam.videoClick.Add(gtx.Ops)
	u.addZoomHandler(gtx)
	area.Pop()
}

// layoutControls are the glass capsules over the video (video is where
// the picture is drawn; drift moves them toward their edges as they hide):
// Back, name and status at the top left; Cameras and the inspector at the
// top right; quality, listening, snapshot, pan & tilt and fullscreen in the
// bottom centre; the pan & tilt pad at the bottom right.
func (u *UI) layoutControls(gtx layout.Context, video image.Rectangle, drift int) {
	c := &u.cam
	if c.back.Clicked(gtx) {
		u.Back()
	}
	live := u.camLive()
	if c.snap.Clicked(gtx) && live {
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
	if c.camsBtn.Clicked(gtx) {
		u.toggleSidebar()
	}
	if c.padBtn.Clicked(gtx) {
		c.pad = !c.pad
	}
	size := gtx.Constraints.Max
	mg := gtx.Dp(gap3)
	focus := false
	watch := func(tags ...event.Tag) {
		for _, t := range tags {
			if gtx.Focused(t) {
				focus = true
			}
		}
	}
	plain := IconOpts{OnVideo: true, Plain: true}
	d, _ := u.device(u.cameraID)
	// The capsules sit in the letterbox bars when they fit there, else
	// inside the picture: never half on each (spec "Stage 7c: Fixes").
	topY := func(h int) int {
		if bar := video.Min.Y; bar > 0 && !capsuleInBar(bar, h, mg) {
			return video.Min.Y + mg
		}
		return mg
	}
	bottomY := func(h int) int {
		if bar := size.Y - video.Max.Y; bar > 0 && !capsuleInBar(bar, h, mg) {
			return video.Max.Y - mg - h
		}
		return size.Y - mg - h
	}

	// Top left: Back · name · status.
	c.capTop = u.videoGroup(gtx, &c.glass, video, func(sz image.Point) image.Point { return image.Pt(mg, topY(sz.Y)-drift) },
		func(gtx layout.Context) layout.Dimensions {
			return u.iconBtn(gtx, &c.back, icBack, "Back", plain)
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, size.X/2)
			return layout.Inset{Left: 2, Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.text(tsHeadline, rgb(0xFFFFFF), d.Name()).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						st, ok := u.viewStatus()
						if !ok {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.statusDot(gtx, st)
						})
					}),
				)
			})
		})

	// Top right: Cameras (when the sidebar is hidden) · Inspector.
	u.videoGroup(gtx, &c.glass, video, func(sz image.Point) image.Point { return image.Pt(size.X-mg-sz.X, topY(sz.Y)-drift) },
		func(gtx layout.Context) layout.Dimensions {
			tip := "Cameras"
			if u.sidebarDocked() {
				tip = "Hide the sidebar"
			}
			return u.iconBtn(gtx, &c.camsBtn, icSidebar, tip, plain)
		},
		func(gtx layout.Context) layout.Dimensions {
			o := plain
			o.Toggled, o.Side = c.panelOpen && !u.fullscreen || u.fullscreen && c.fullPanel, TipLeft
			return u.iconBtn(gtx, &c.panelBtn, icInspector, "Inspector (I)", o)
		})

	// Bottom centre, QuickTime-style.
	fullIcon, fullTip := icFullscreen, "Fullscreen (F)"
	if u.fullscreen {
		fullIcon, fullTip = icFullscreenExit, "Leave fullscreen (F)"
	}
	q := u.cameraQuality(u.cameraID)
	above := plain
	above.Side = TipAbove
	bar := u.videoGroup(gtx, &c.glass, video, func(sz image.Point) image.Point {
		return image.Pt((size.X-sz.X)/2, bottomY(sz.Y)+drift)
	},
		func(gtx layout.Context) layout.Dimensions {
			sel := 0
			if q == relay.QualitySD {
				sel = 1
			}
			c.qualitySeg.OnVideo = true
			dims, p := u.segmented(gtx, &c.qualitySeg, []string{"HD", "SD"}, nil, sel)
			if p >= 0 {
				u.toggleQuality()
			}
			return dims
		},
		groupDivider,
		func(gtx layout.Context) layout.Dimensions {
			if u.d.Listen == nil {
				return layout.Dimensions{}
			}
			ic, tip := icVolumeOff, "Listen (M)"
			if c.listening {
				ic, tip = icVolumeUp, "Stop listening (M)"
			}
			o := above
			o.Toggled = c.listening
			return u.iconBtn(gtx, &c.listenBtn, ic, tip, o)
		},
		func(gtx layout.Context) layout.Dimensions {
			if !c.listening || size.X < gtx.Dp(480) { // narrow: the volume is in Settings
				return layout.Dimensions{}
			}
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(110), gtx.Dp(32)))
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
		},
		func(gtx layout.Context) layout.Dimensions {
			o := above
			o.Disabled = !live // nothing to save yet
			return u.iconBtn(gtx, &c.snap, icSnapshot, "Snapshot (S)", o)
		},
		func(gtx layout.Context) layout.Dimensions {
			if !u.ptzVisible() {
				return layout.Dimensions{}
			}
			o := above
			o.Toggled = c.pad
			return u.iconBtn(gtx, &c.padBtn, icPTZ, "Pan & tilt (P)", o)
		},
		groupDivider,
		func(gtx layout.Context) layout.Dimensions {
			return u.iconBtn(gtx, &c.full, fullIcon, fullTip, above)
		},
	)
	c.capBar = bar
	if u.ptzVisible() && c.pad { // after the bars: Tab follows the visual order
		u.layoutPTZ(gtx, video, image.Pt(size.X-mg, bar.Min.Y-mg))
	}
	if c.volDragging && !c.volume.Dragging() {
		u.saveSettings()
	}
	c.volDragging = c.volume.Dragging()
	watch(&c.back, &c.camsBtn, &c.panelBtn, &c.listenBtn, &c.snap, &c.full, &c.padBtn)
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

// statusDot is a status as a coloured dot and its word, for dark glass.
func (u *UI) statusDot(gtx layout.Context, st Status) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	col := onVideo(st.Color)
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			s := gtx.Dp(7)
			paint.FillShape(gtx.Ops, col, clip.Ellipse{Max: image.Pt(s, s)}.Op(gtx.Ops))
			return layout.Dimensions{Size: image.Pt(s+gtx.Dp(5), s)}
		}),
		layout.Rigid(u.text(tsCaption, rgb(0xE5E5EA), st.Label).Layout),
	)
}

// viewStatus is the camera view's status chip: Live, Offline, Connecting…
// or Not playing. Its colours are for dark glass, and match the overlay.
func (u *UI) viewStatus() (Status, bool) {
	if u.camFeed == nil {
		return Status{}, false
	}
	st := u.camFeed.Status()
	if st.State == video.Playing {
		return Status{Label: "Live", Icon: icOnline, Color: darkPalette.Live}, true
	}
	if av, _ := u.camAvailability(); av == video.Offline {
		return Status{Label: "Offline", Icon: icOffline, Color: darkPalette.Offline}, true
	}
	if st.State == video.Failed {
		return Status{Label: "Not playing", Icon: icWarning, Color: darkPalette.Warn}, true
	}
	return Status{Label: "Connecting…", Icon: icSchedule, Color: darkPalette.Warn}, true
}

// camAvailability is what is known about the open camera streaming (the
// SD feed keeps it, as for tiles and the sidebar).
func (u *UI) camAvailability() (video.Availability, time.Time) {
	d, ok := u.device(u.cameraID)
	if !ok {
		return video.Unknown, time.Time{}
	}
	return u.d.Feeds.Get(d, relay.QualitySD).Availability()
}

// capsuleInBar reports whether a capsule h tall fits in a letterbox bar
// with its margins.
func capsuleInBar(bar, h, margin int) bool { return bar >= h+2*margin }

// camLive reports a live picture in the camera view (something to save).
func (u *UI) camLive() bool {
	return u.camFeed != nil && u.camFeed.Frame() != nil && u.camFeed.Status().State == video.Playing
}

// retrier is a feed that can cut its retry wait short (Try now).
type retrier interface{ RetryNow() }

// aboveCapsule is the lowest y (video-area coordinates) a floating element
// may reach: mg above the bottom capsule (where it is, or was), else above
// the area's bottom.
func (u *UI) aboveCapsule(area image.Point, mg int) int {
	if c := u.cam.capBar; !c.Empty() {
		return c.Min.Y - mg
	}
	return area.Y - mg
}
