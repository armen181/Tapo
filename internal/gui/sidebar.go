package gui

import (
	"image"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

const (
	sidebarWidth unit.Dp = 260
	drawerWidth  unit.Dp = 280
)

// sidebarVisible: the camera list sits beside the video on medium and wide
// windows, except in fullscreen.
func sidebarVisible(w unit.Dp, fullscreen bool) bool {
	return !fullscreen && sizeClass(w) != Compact
}

// switchCamera shows another camera in the camera view: the current feed is
// released and the new one starts at its saved quality.
func (u *UI) switchCamera(id string) {
	u.cam.drawerOpen = false
	if id == u.cameraID || u.screen != ScreenCamera {
		return
	}
	u.releaseCamFeedNow()
	u.stopListening()
	u.cameraID = id
	u.acquireCamFeed()
	u.redraw()
}

func (u *UI) sideRow(id string) *widget.Clickable {
	if u.cam.rows == nil {
		u.cam.rows = map[string]*widget.Clickable{}
	}
	b, ok := u.cam.rows[id]
	if !ok {
		b = new(widget.Clickable)
		u.cam.rows[id] = b
	}
	return b
}

// layoutSidebar is the camera list: header and one row per camera.
func (u *UI) layoutSidebar(gtx layout.Context, width unit.Dp) layout.Dimensions {
	size := image.Pt(gtx.Dp(width), gtx.Constraints.Max.Y)
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, colSurface, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colBorder, clip.Rect{Min: image.Pt(size.X-gtx.Dp(1), 0), Max: size}.Op())
	cams := u.d.Account.Cameras()
	for _, d := range cams {
		if u.sideRow(d.DeviceID).Clicked(gtx) {
			u.switchCamera(d.DeviceID)
		}
	}
	u.cam.sideList.Axis = layout.Vertical
	gtx.Constraints.Min = image.Point{}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 16, Top: 16, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(unit.Sp(15), colText, "Cameras")
				l.Font.Weight = font.Medium
				return l.Layout(gtx)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X -= gtx.Dp(1) // keep the border
			list := material.List(u.th, &u.cam.sideList)
			list.AnchorStrategy = material.Overlay // rows use the full width
			return list.Layout(gtx, len(cams), func(gtx layout.Context, i int) layout.Dimensions {
				return u.sidebarRow(gtx, cams[i])
			})
		}),
	)
	return layout.Dimensions{Size: size}
}

// sidebarRow: picture, name and status dot; the current camera is
// highlighted with an accent bar.
func (u *UI) sidebarRow(gtx layout.Context, d tapo.Device) layout.Dimensions {
	btn := u.sideRow(d.DeviceID)
	current := d.DeviceID == u.cameraID
	feed := u.d.Feeds.Get(d, relay.QualitySD)
	status := feed
	if current && u.camFeed != nil {
		status = u.camFeed // the view's own quality is the one playing
	}
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(56))
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		pointer.CursorPointer.Add(gtx.Ops)
		switch {
		case current:
			paint.FillShape(gtx.Ops, colSurfaceHover, clip.Rect{Max: size}.Op())
			paint.FillShape(gtx.Ops, colAccent, clip.Rect{Max: image.Pt(gtx.Dp(3), size.Y)}.Op())
		case btn.Hovered():
			paint.FillShape(gtx.Ops, colorAlpha(colSurfaceHover, 150), clip.Rect{Max: size}.Op())
		}
		gtx.Constraints = layout.Constraints{Max: size}
		layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if current && u.camFeed != nil {
						if img := u.camFeed.Frame(); img != nil {
							// The live frame is already on the GPU for the video.
							return u.rowImage(gtx, u.cam.video.get(img))
						}
					}
					return u.rowPicture(gtx, d, feed)
				}),
				layout.Rigid(layout.Spacer{Width: 12}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					c := colTextDim
					if current {
						c = colText
					}
					return u.label(unit.Sp(14), c, d.Name()).Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					st, ok := camStatus(status, u.d.Now())
					if !ok {
						return layout.Dimensions{}
					}
					c := st.Color
					s := gtx.Dp(8)
					paint.FillShape(gtx.Ops, c, clip.Ellipse{Max: image.Pt(s, s)}.Op(gtx.Ops))
					return layout.Dimensions{Size: image.Pt(s, s)}
				}),
			)
		})
		return layout.Dimensions{Size: size}
	})
}

// rowPicture is a 72x40 rounded picture of the camera (or a placeholder).
func (u *UI) rowPicture(gtx layout.Context, d tapo.Device, feed Feed) layout.Dimensions {
	size := image.Pt(gtx.Dp(72), gtx.Dp(40))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(6)).Push(gtx.Ops).Pop()
	img := feed.Thumbnail()
	if img == nil {
		paint.FillShape(gtx.Ops, rgb(0x14171B), clip.Rect{Max: size}.Op())
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
			return icCamera.Layout(gtx, rgb(0x3A4049))
		})
		return layout.Dimensions{Size: size}
	}
	return u.rowImage(gtx, u.thumbCache(d.DeviceID).get(img))
}

// rowImage draws a 72x40 rounded picture.
func (u *UI) rowImage(gtx layout.Context, src paint.ImageOp) layout.Dimensions {
	size := image.Pt(gtx.Dp(72), gtx.Dp(40))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(6)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, colBlack, clip.Rect{Max: size}.Op())
	widget.Image{Src: src, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	return layout.Dimensions{Size: size}
}

// layoutDrawer slides the camera list in from the left over a scrim.
func (u *UI) layoutDrawer(gtx layout.Context) {
	if u.cam.scrim.Clicked(gtx) {
		u.cam.drawerOpen = false
		return
	}
	full := gtx.Constraints.Max
	u.cam.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: full}.Op())
		return layout.Dimensions{Size: full}
	})
	w := min(drawerWidth, unit.Dp(float32(full.X)/gtx.Metric.PxPerDp)-48)
	panel := gtx
	panel.Constraints = layout.Exact(image.Pt(gtx.Dp(w), full.Y))
	u.cam.drawerPanel.Layout(panel, func(gtx layout.Context) layout.Dimensions {
		return u.layoutSidebar(gtx, w)
	})
}
