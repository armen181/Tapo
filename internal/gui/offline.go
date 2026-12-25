package gui

import (
	"fmt"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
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
	u.emptyState(gtx, icOffline, "Can't reach Tapo", fmt.Sprintf("Check your internet connection. Your sign-in is kept.\nRetrying in %d s", wait), &u.offline.retry, "Retry now")
}
