package gui

import (
	"fmt"
	"image"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

// device finds a camera by id.
func (u *UI) device(id string) (tapo.Device, bool) {
	for _, d := range u.d.Account.Cameras() {
		if d.DeviceID == id {
			return d, true
		}
	}
	return tapo.Device{}, false
}

func (u *UI) cardButton(id string) *widget.Clickable {
	if u.cards == nil {
		u.cards = map[string]*widget.Clickable{}
	}
	b, ok := u.cards[id]
	if !ok {
		b = new(widget.Clickable)
		u.cards[id] = b
	}
	return b
}

func (u *UI) thumbCache(id string) *imgCache {
	if u.thumbs == nil {
		u.thumbs = map[string]*imgCache{}
	}
	c, ok := u.thumbs[id]
	if !ok {
		c = new(imgCache)
		u.thumbs[id] = c
	}
	return c
}

// layoutCameras is the responsive grid of camera cards.
func (u *UI) layoutCameras(gtx layout.Context) layout.Dimensions {
	cams := u.d.Account.Cameras()
	for _, d := range cams {
		if u.cardButton(d.DeviceID).Clicked(gtx) {
			u.OpenCamera(d.DeviceID)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	}
	w := widthDp(gtx)
	pad := unit.Dp(24)
	if sizeClass(w) == Compact {
		pad = 16
	}
	cols := cardColumns(w)
	rows := (len(cams) + cols - 1) / cols
	u.camList.Axis = layout.Vertical
	if len(cams) == 0 {
		return layout.Center.Layout(gtx, u.label(unit.Sp(15), colTextDim, "No cameras on this account").Layout)
	}
	return material.List(u.th, &u.camList).Layout(gtx, rows+1, func(gtx layout.Context, i int) layout.Dimensions {
		if i == 0 {
			return u.camerasHeader(gtx, pad, len(cams))
		}
		start := (i - 1) * cols
		children := make([]layout.FlexChild, 0, 2*cols)
		for c := 0; c < cols; c++ {
			if c > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: 16}.Layout))
			}
			idx := start + c
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if idx >= len(cams) {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, 0)}
				}
				return u.cameraCard(gtx, cams[idx])
			}))
		}
		return layout.Inset{Left: pad, Right: pad, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx, children...)
		})
	})
}

func (u *UI) camerasHeader(gtx layout.Context, pad unit.Dp, n int) layout.Dimensions {
	return layout.Inset{Top: pad, Left: pad, Right: pad, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if u.notice == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.banner(gtx, u.notice)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(unit.Sp(22), colText, "Cameras")
						l.Font.Weight = font.Bold
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: 12}.Layout),
					layout.Rigid(u.label(unit.Sp(14), colTextDim, fmt.Sprintf("%d cameras", n)).Layout),
				)
			}),
		)
	})
}

// banner is an informational strip with a warning icon.
func (u *UI) banner(gtx layout.Context, msg string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return panel(gtx, colSurface, 10, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
					return icWarning.Layout(gtx, rgb(0xF2C14E))
				}),
				layout.Rigid(layout.Spacer{Width: 12}.Layout),
				layout.Flexed(1, u.wrapLabel(unit.Sp(14), colTextDim, msg, text.Start).Layout),
			)
		})
	})
}

// cameraCard is a 16:9 thumbnail with the name and model under it.
func (u *UI) cameraCard(gtx layout.Context, d tapo.Device) layout.Dimensions {
	btn := u.cardButton(d.DeviceID)
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := gtx.Constraints.Max.X
		thumbH := w * 9 / 16
		textH := gtx.Dp(64)
		size := image.Pt(w, thumbH+textH)
		defer clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(radius)).Push(gtx.Ops).Pop()
		pointer.CursorPointer.Add(gtx.Ops)
		bg := colSurface
		if btn.Hovered() {
			bg = colSurfaceHover
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())

		thumb := gtx
		thumb.Constraints = layout.Exact(image.Pt(w, thumbH))
		u.thumbnail(thumb, d)

		textArea := gtx
		textArea.Constraints = layout.Exact(image.Pt(w, textH))
		stack := clip.Rect{Min: image.Pt(0, thumbH), Max: size}.Push(gtx.Ops)
		layoutAt(textArea, image.Pt(0, thumbH), func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(unit.Sp(15), colText, d.Name())
						l.Font.Weight = font.Medium
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 2}.Layout),
					layout.Rigid(u.label(unit.Sp(13), colTextDim, d.Model).Layout),
				)
			})
		})
		stack.Pop()
		return layout.Dimensions{Size: size}
	})
}

// thumbnail fills the area with the camera's last frame, or a placeholder.
func (u *UI) thumbnail(gtx layout.Context, d tapo.Device) {
	size := gtx.Constraints.Max
	img := u.d.Feeds.Get(d, relay.QualitySD).Thumbnail()
	if img == nil {
		paint.FillShape(gtx.Ops, rgb(0x14171B), clip.Rect{Max: size}.Op())
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(40), gtx.Dp(40)))
			return icCamera.Layout(gtx, rgb(0x3A4049))
		})
		return
	}
	paint.FillShape(gtx.Ops, colBlack, clip.Rect{Max: size}.Op())
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	widget.Image{Src: u.thumbCache(d.DeviceID).get(img), Fit: widget.Cover, Position: layout.Center}.Layout(gtx)
}
