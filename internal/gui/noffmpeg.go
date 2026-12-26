package gui

import (
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/video"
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
	msg := "Tapo Viewer uses FFmpeg to decode the cameras' video."
	if hint != "" {
		msg += "\n\n" + hint
	}
	label := "Try again"
	if u.ff.busy {
		label = "Checking…"
	}
	u.emptyState(gtx, icWarning, "FFmpeg is needed to show video", msg, &u.ff.retry, label)
}
