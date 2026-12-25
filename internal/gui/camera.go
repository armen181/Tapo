package gui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/video"
)

type cameraView struct {
	back, snap, full widget.Clickable
	quality, info    widget.Clickable
	closeInfo        widget.Clickable
	video            imgCache

	lastMove       time.Time     // last pointer movement over the video
	hoverTag       bool          // event tag for that movement
	videoClick     gesture.Click // double click → fullscreen
	infoOpen       bool
	infoList       widget.List
	panelTab       int // 0 Info, 1 Controls
	tabs           [2]widget.Clickable
	ctl            ctlState
	confirmRestart bool
	ptz            ptzState
	arrowRects     [4]image.Rectangle // pan/tilt arrows, relative to the video area
	saveOpen       bool               // the "save position" dialog
	presetName     widget.Editor
	saveYes        widget.Clickable
	saveNo         widget.Clickable
	saveScrim      widget.Clickable // the dialog's backdrop and body take the pointer
	saveBody       widget.Clickable
	listening      bool
	listenStarting bool          // Start is on its way
	listenTail     chan struct{} // Start/Stop run in order
	volDragging    bool
	listenBtn      widget.Clickable
	volume         widget.Float
	sheetPanel     widget.Clickable // the compact info sheet swallows the pointer

	drawerOpen  bool                         // compact: the camera list slid in
	drawerBtn   widget.Clickable             // opens the drawer
	scrim       widget.Clickable             // closes it
	drawerPanel widget.Clickable             // swallows clicks on the drawer itself
	rows        map[string]*widget.Clickable // sidebar rows by camera id
	sideList    widget.List
}

func (u *UI) initCamera() {
	u.onEnter[ScreenCamera] = u.acquireCamFeed
	u.onLeave[ScreenCamera] = func() {
		u.releaseCamFeed()
		u.stopListening()
		u.cam.drawerOpen, u.cam.infoOpen, u.cam.confirmRestart, u.cam.saveOpen = false, false, false, false
		u.cam.ctl.id = "" // reload when the camera view opens again
		if u.fullscreen {
			u.setFullscreen(false)
		}
	}
}

// acquireCamFeed starts the current camera's feed at its quality.
func (u *UI) acquireCamFeed() {
	if u.cam.ctl.id != u.cameraID {
		u.loadControls()
	}
	if d, ok := u.device(u.cameraID); ok {
		u.camFeed = u.d.Feeds.Get(d, u.cameraQuality(d.DeviceID))
		u.camFeed.Acquire()
	}
}

func (u *UI) releaseCamFeed() {
	if u.camFeed != nil {
		u.camFeed.Release()
		u.camFeed = nil
	}
}

// releaseCamFeedNow stops the current feed at once (switching camera or
// quality): the old stream must not compete with the new one.
func (u *UI) releaseCamFeedNow() {
	if u.camFeed != nil {
		u.camFeed.ReleaseNow()
		u.camFeed = nil
	}
}

// layoutCameraBar: back, the drawer button (compact), camera name and model.
func (u *UI) layoutCameraBar(gtx layout.Context) layout.Dimensions {
	if u.cam.back.Clicked(gtx) {
		u.Back()
	}
	if u.cam.drawerBtn.Clicked(gtx) {
		u.cam.drawerOpen = !u.cam.drawerOpen
	}
	d, _ := u.device(u.cameraID)
	compact := sizeClass(widthDp(gtx)) == Compact
	return u.bar.frame(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return iconButton(gtx, &u.cam.back, icBack, colText, 24)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !compact {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return iconButton(gtx, &u.cam.drawerBtn, icList, colText, 24)
				})
			}),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(unit.Sp(18), colText, d.Name())
						l.Font.Weight = font.Medium
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(u.label(unit.Sp(13), colTextDim, d.Model).Layout),
				)
			}),
		)
	})
}

// layoutCamera is the camera sidebar (or drawer), the live video and the
// info panel (or sheet).
func (u *UI) layoutCamera(gtx layout.Context) layout.Dimensions {
	side := sidebarVisible(widthDp(gtx), u.fullscreen)
	if side {
		u.cam.drawerOpen = false
	}
	var children []layout.FlexChild
	if side {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSidebar(gtx, sidebarWidth)
		}))
	}
	children = append(children, layout.Flexed(1, u.layoutVideo))
	beside := infoBeside(widthDp(gtx))
	if u.cam.infoOpen && beside {
		children = append(children, layout.Rigid(u.layoutInfoPanel))
	}
	dims := layout.Flex{}.Layout(gtx, children...)
	if u.cam.infoOpen && !beside {
		sheet := gtx
		if side { // keep the camera list visible; the sheet covers the video
			x := gtx.Dp(sidebarWidth)
			sheet.Constraints.Max.X -= x
			defer op.Offset(image.Pt(x, 0)).Push(gtx.Ops).Pop()
		}
		u.layoutInfoSheet(sheet)
	}
	if u.cam.drawerOpen && !side && !u.fullscreen {
		u.layoutDrawer(gtx)
	}
	u.followListener()
	if u.cam.confirmRestart {
		u.layoutRestartDialog(gtx)
	}
	if u.cam.saveOpen {
		u.layoutSavePreset(gtx)
	}
	return dims
}

// layoutVideo is the live video, letterboxed, with its status overlay and
// the controls that hide while it plays.
func (u *UI) layoutVideo(gtx layout.Context) layout.Dimensions {
	fill(gtx, colBlack)
	size := gtx.Constraints.Max
	if u.camFeed == nil {
		return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "Camera not found").Layout)
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	u.handleVideoInput(gtx, size)
	img := u.camFeed.Frame()
	if img != nil {
		widget.Image{Src: u.cam.video.get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	st := u.camFeed.Status()
	u.videoOverlay(gtx, st, img != nil, false)
	now := u.d.Now()
	if !u.overlayVisible(now) {
		pointer.CursorNone.Add(gtx.Ops)
		return layout.Dimensions{Size: size}
	}
	u.layoutControls(gtx)
	if u.camFeed != nil && u.camFeed.Status().State == video.Playing {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(u.cam.lastMove.Add(overlayHide).Sub(now))})
	}
	return layout.Dimensions{Size: size}
}

// videoOverlay shows connecting / failed states over a video area. small
// is used for grid cells.
func (u *UI) videoOverlay(gtx layout.Context, st video.Status, hasPicture, small bool) {
	if st.State == video.Playing {
		return
	}
	if hasPicture {
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: gtx.Constraints.Max}.Op())
	}
	textSize, spin := unit.Sp(15), unit.Dp(36)
	if small {
		textSize, spin = 13, 24
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(440))
		switch st.State {
		case video.Failed:
			now := u.d.Now()
			retry := "Retrying…"
			if wait := st.RetryAt.Sub(now); wait > 0 {
				retry = fmt.Sprintf("Retrying in %d s", int(math.Ceil(wait.Seconds())))
				gtx.Execute(op.InvalidateCmd{At: now.Add(time.Second)})
			}
			msg := "The camera stopped"
			if st.Err != nil {
				msg = friendly(st.Err)
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(spin), gtx.Dp(spin)))
					return icWarning.Layout(gtx, rgb(0xF2C14E))
				}),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(u.wrapLabel(textSize, colText, msg, text.Middle).Layout),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
				layout.Rigid(u.label(textSize-1, colTextDim, retry).Layout),
			)
		default:
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(spin), gtx.Dp(spin)))
					l := material.Loader(u.th)
					l.Color = colAccent
					return l.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(u.label(textSize, colTextDim, "Connecting…").Layout),
			)
		}
	})
}

// cameraQuality is the camera view's quality for a camera (default HD).
func (u *UI) cameraQuality(id string) relay.Quality {
	if q := u.d.Settings.Quality[id]; q != "" {
		return relay.Quality(q)
	}
	return relay.QualityHD
}
