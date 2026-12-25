package gui

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/video"
)

type noFFmpegView struct {
	retry widget.Clickable
	busy  bool
	err   error
}

// RetryFFmpeg looks for FFmpeg again (after the user installed it).
func (u *UI) RetryFFmpeg() {
	if u.ff.busy || u.d.RetryFFmpeg == nil {
		return
	}
	u.ff.busy = true
	u.run(func() func() {
		err := u.d.RetryFFmpeg()
		return func() {
			u.ff.busy = false
			if err != nil {
				u.ff.err = err
				return
			}
			u.d.FFmpegErr, u.ff.err = nil, nil
			u.restore()
		}
	})
}

// layoutNoFFmpeg explains what is missing and how to install it.
func (u *UI) layoutNoFFmpeg(gtx layout.Context) {
	if u.ff.retry.Clicked(gtx) {
		u.RetryFFmpeg()
	}
	err := u.ff.err
	if err == nil {
		err = u.d.FFmpegErr
	}
	hint := ""
	if err != nil {
		hint = strings.TrimPrefix(err.Error(), video.ErrNoFFmpeg.Error()+": ")
		hint = strings.ToUpper(hint[:1]) + hint[1:] + "."
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(460), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return panel(gtx, colSurface, 16, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(32).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(48), gtx.Dp(48)))
						return icWarning.Layout(gtx, rgb(0xF2C14E))
					}),
					layout.Rigid(layout.Spacer{Height: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.wrapLabel(unit.Sp(20), colText, "FFmpeg is needed to show video", text.Middle)
						l.Font.Weight = font.Bold
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 10}.Layout),
					layout.Rigid(u.wrapLabel(unit.Sp(14), colTextDim,
						"Tapo Viewer uses FFmpeg to decode the cameras' video.", text.Middle).Layout),
					layout.Rigid(layout.Spacer{Height: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return panel(gtx, colBg, 10, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(14).Layout(gtx, u.wrapLabel(unit.Sp(14), colText, hint, text.Middle).Layout)
						})
					}),
					layout.Rigid(layout.Spacer{Height: 24}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.accentButton(gtx, &u.ff.retry, icRefresh, "Try again", u.ff.busy)
					}),
				)
			})
		})
	})
}

// accentButton is a full-width accent button with an icon (a spinner when busy).
func (u *UI) accentButton(gtx layout.Context, btn *widget.Clickable, ic *widget.Icon, label string, busy bool) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if busy {
		gtx = gtx.Disabled()
	}
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := colAccent
		if btn.Hovered() {
			bg = rgb(0x1FCFC0)
		}
		return panel(gtx, bg, 10, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(46)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
						if busy {
							l := material.Loader(u.th)
							l.Color = colOnAccent
							return l.Layout(gtx)
						}
						return ic.Layout(gtx, colOnAccent)
					}),
					layout.Rigid(layout.Spacer{Width: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(unit.Sp(16), colOnAccent, label)
						l.Font.Weight = font.Medium
						return l.Layout(gtx)
					}),
				)
			})
		})
	})
}
