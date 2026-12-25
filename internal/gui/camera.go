package gui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/font"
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
	video            imgCache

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
		u.cam.drawerOpen = false
		if u.fullscreen {
			u.setFullscreen(false)
		}
	}
}

// acquireCamFeed starts the current camera's feed at its quality.
func (u *UI) acquireCamFeed() {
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

// layoutCameraBar: back, camera name and model, Snapshot and Fullscreen.
func (u *UI) layoutCameraBar(gtx layout.Context) layout.Dimensions {
	if u.cam.back.Clicked(gtx) {
		u.Back()
	}
	if u.cam.snap.Clicked(gtx) {
		u.snapshot()
	}
	if u.cam.full.Clicked(gtx) {
		u.setFullscreen(!u.fullscreen)
	}
	if u.cam.drawerBtn.Clicked(gtx) {
		u.cam.drawerOpen = !u.cam.drawerOpen
	}
	d, _ := u.device(u.cameraID)
	compact := sizeClass(widthDp(gtx)) == Compact
	return u.bar.frame(gtx, func(gtx layout.Context) layout.Dimensions {
		fullIcon, fullLabel := icFullscreen, "Fullscreen"
		if u.fullscreen {
			fullIcon, fullLabel = icFullscreenExit, "Exit fullscreen"
		}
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
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.toolButton(gtx, &u.cam.snap, icSnapshot, "Snapshot", compact)
			}),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.toolButton(gtx, &u.cam.full, fullIcon, fullLabel, compact)
			}),
		)
	})
}

// toolButton is an icon (plus label when there's room) with a hover pill.
func (u *UI) toolButton(gtx layout.Context, btn *widget.Clickable, ic *widget.Icon, label string, compact bool) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := rgb(0x23272E)
		if btn.Hovered() {
			bg = colBorder
		}
		return panel(gtx, bg, 18, func(gtx layout.Context) layout.Dimensions {
			in := layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 14}
			if compact {
				in = layout.UniformInset(8)
			}
			return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
						return ic.Layout(gtx, colText)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if compact {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, u.label(unit.Sp(14), colText, label).Layout)
					}),
				)
			})
		})
	})
}

// layoutCamera is the camera sidebar (or drawer) and the live video.
func (u *UI) layoutCamera(gtx layout.Context) layout.Dimensions {
	if sidebarVisible(widthDp(gtx), u.fullscreen) {
		u.cam.drawerOpen = false
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutSidebar(gtx, sidebarWidth)
			}),
			layout.Flexed(1, u.layoutVideo),
		)
	}
	dims := u.layoutVideo(gtx)
	if u.cam.drawerOpen && !u.fullscreen {
		u.layoutDrawer(gtx)
	}
	return dims
}

// layoutVideo is the live video, letterboxed, with its status overlay.
func (u *UI) layoutVideo(gtx layout.Context) layout.Dimensions {
	fill(gtx, colBlack)
	if u.camFeed == nil {
		return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "Camera not found").Layout)
	}
	img := u.camFeed.Frame()
	if img != nil {
		widget.Image{Src: u.cam.video.get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	u.videoOverlay(gtx, u.camFeed.Status(), img != nil, false)
	return layout.Dimensions{Size: gtx.Constraints.Max}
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
