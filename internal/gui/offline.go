package gui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

// offlineState: the cloud couldn't be reached at start; retry by itself.
type offlineState struct {
	attempt int
	err     error
	retryAt time.Time
	retry   widget.Clickable
}

// offlineBackoff: 5, 10, 20, then every 30 s.
func offlineBackoff(attempt int) time.Duration {
	return [...]time.Duration{5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second}[min(attempt, 4)-1]
}

func (u *UI) layoutOffline(gtx layout.Context) {
	now := u.d.Now()
	if u.offline.retry.Clicked(gtx) || !now.Before(u.offline.retryAt) {
		u.restore() // shows "Connecting…" while it tries
		return
	}
	gtx.Execute(op.InvalidateCmd{At: now.Add(time.Second)})
	wait := int(math.Ceil(u.offline.retryAt.Sub(now).Seconds()))
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(420), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return panel(gtx, colSurface, 16, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(32).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(44), gtx.Dp(44)))
						return icWarning.Layout(gtx, rgb(0xF2C14E))
					}),
					layout.Rigid(layout.Spacer{Height: 14}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.wrapLabel(unit.Sp(20), colText, "Can't reach Tapo", text.Middle)
						l.Font.Weight = font.Bold
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(u.wrapLabel(unit.Sp(14), colTextDim,
						"Check your internet connection. Your sign-in is kept.", text.Middle).Layout),
					layout.Rigid(layout.Spacer{Height: 6}.Layout),
					layout.Rigid(u.wrapLabel(unit.Sp(13), colTextDim, fmt.Sprintf("Retrying in %d s", wait), text.Middle).Layout),
					layout.Rigid(layout.Spacer{Height: 22}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.accentButton(gtx, &u.offline.retry, icRefresh, "Retry now", false)
					}),
				)
			})
		})
	})
}
