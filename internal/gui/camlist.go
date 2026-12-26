package gui

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

// camListWidth is the camera list beside the video (≥ 1600 dp windows).
const camListWidth unit.Dp = 240

// switchCamera shows another camera in the camera view: the current feed is
// released and the new one starts at its saved quality.
func (u *UI) switchCamera(id string) {
	u.cam.listOpen = false
	u.cam.listSheet.set(false, u.d.Now())
	if id == u.cameraID || u.screen != ScreenCamera {
		return
	}
	u.releaseCamFeedNow()
	u.stopListening()
	u.cameraID = id
	u.acquireCamFeed()
	u.updateTitle()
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

// nextCamera moves to the previous (-1) or next (+1) camera, wrapping.
func (u *UI) nextCamera(step int) {
	cams := u.d.Account.Cameras()
	if len(cams) < 2 {
		return
	}
	at := 0
	for i, d := range cams {
		if d.DeviceID == u.cameraID {
			at = i
		}
	}
	u.switchCamera(cams[(at+step+len(cams))%len(cams)].DeviceID)
}

// layoutCamList is the camera list: a title and one row per camera.
func (u *UI) layoutCamList(gtx layout.Context) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints = layout.Exact(size)
	paint.FillShape(gtx.Ops, colSidebar, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Min: image.Pt(size.X-gtx.Dp(1), 0), Max: size}.Op())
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
			return layout.Inset{Left: gap4, Right: gap4, Top: gap4, Bottom: gap2}.Layout(gtx, u.text(tsHeadline, colText, "Cameras").Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X -= gtx.Dp(1) // keep the border
			list := material.List(u.th, &u.cam.sideList)
			list.AnchorStrategy = material.Overlay
			return list.Layout(gtx, len(cams), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: gap2, Right: gap2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.camListRow(gtx, cams[i])
				})
			})
		}),
	)
	return layout.Dimensions{Size: size}
}

// camListRow: picture, name and status; the current camera is selected.
func (u *UI) camListRow(gtx layout.Context, d tapo.Device) layout.Dimensions {
	btn := u.sideRow(d.DeviceID)
	current := d.DeviceID == u.cameraID
	feed := u.d.Feeds.Get(d, relay.QualitySD)
	status := feed
	if current && u.camFeed != nil {
		status = u.camFeed // the view's own quality is the one playing
	}
	return u.listRow(gtx, btn, current, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(56)
		return vcenter(gtx, func(gtx layout.Context) layout.Dimensions { // centred in the 56 dp row
			return layout.Inset{Left: gap2, Right: gap2, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if current && u.camFeed != nil {
							if img := u.camFeed.Frame(); img != nil {
								return u.rowImage(gtx, u.cam.video.get(img)) // already on the GPU for the video
							}
						}
						return u.rowPicture(gtx, d, feed)
					}),
					layout.Rigid(layout.Spacer{Width: gap3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.text(tsCallout, colText, d.Name()).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								st, ok := camStatus(status, u.d.Now())
								if !ok {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(10), gtx.Dp(10)))
											return st.Icon.Layout(gtx, st.Color)
										}),
										layout.Rigid(layout.Spacer{Width: gap1}.Layout),
										layout.Rigid(u.text(tsCaption, colTextSecondary, st.Label).Layout),
									)
								})
							}),
						)
					}),
				)
			})
		})
	})
}

// rowPicture is a 64×36 rounded picture of the camera (or a placeholder).
func (u *UI) rowPicture(gtx layout.Context, d tapo.Device, feed Feed) layout.Dimensions {
	size := image.Pt(gtx.Dp(64), gtx.Dp(36))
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

// rowImage draws a 64×36 rounded picture.
func (u *UI) rowImage(gtx layout.Context, src paint.ImageOp) layout.Dimensions {
	size := image.Pt(gtx.Dp(64), gtx.Dp(36))
	gtx.Constraints = layout.Exact(size)
	defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(6)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, colBlack, clip.Rect{Max: size}.Op())
	widget.Image{Src: src, Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
	return layout.Dimensions{Size: size}
}
