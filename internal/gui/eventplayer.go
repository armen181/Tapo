package gui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
)

// Clip plays an event's recorded clip (internal/video.Clip).
type Clip interface {
	Play()
	Pause()
	Seek(t time.Duration)
	Close()
	Frame() *image.RGBA
	State() video.ClipState
	Err() error
	Duration() time.Duration
	Position() time.Duration
}

// eventView is the event player.
type eventView struct {
	e        tapo.Event
	clip     Clip
	video    imgCache
	play     widget.Clickable
	back     widget.Clickable
	seek     gesture.Click
	barWidth int
}

// OpenEvent shows one event: its clip, or its picture.
func (u *UI) OpenEvent(e tapo.Event) {
	if u.screen != ScreenEvents {
		u.evs.stale = true // not opened from the list: reload it on the way back
	}
	if u.screen == ScreenEvent { // another event, e.g. from a notification
		u.leaveEvent()
		u.ev.e = e
		u.enterEvent()
		u.redraw()
		return
	}
	u.ev.e = e
	u.setScreen(ScreenEvent)
}

func (u *UI) enterEvent() {
	if u.ev.e.Clip != nil && u.d.NewClip != nil {
		if c := u.d.NewClip(u.ev.e); c != nil {
			u.ev.clip = c
			c.Play()
		}
	}
}

func (u *UI) leaveEvent() {
	if u.ev.clip != nil {
		u.ev.clip.Close()
		u.ev.clip = nil
	}
}

// toggleClip plays or pauses (replays after the end).
func (u *UI) toggleClip() {
	c := u.ev.clip
	if c == nil {
		return
	}
	switch c.State() {
	case video.ClipPlaying, video.ClipLoading:
		c.Pause()
	default:
		c.Play()
	}
}

// seekClip jumps to a fraction of the clip.
func (u *UI) seekClip(frac float64) {
	if c := u.ev.clip; c != nil {
		c.Seek(time.Duration(min(max(frac, 0), 1) * float64(c.Duration())))
	}
}

// layoutEventBar: back and what the event is.
func (u *UI) layoutEventBar(gtx layout.Context) layout.Dimensions {
	if u.ev.back.Clicked(gtx) {
		u.Back()
	}
	e := u.ev.e
	return u.bar.frame(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return iconButton(gtx, &u.ev.back, icBack, colText, 24) }),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(unit.Sp(17), colText, e.Camera+" · "+tapo.KindLabel(e.Kinds)+" · "+e.Time.Format("Mon 2 Jan 15:04"))
				l.Font.Weight = font.Medium
				return l.Layout(gtx)
			}),
		)
	})
}

// layoutEvent is the event player: the clip with play/pause and a
// progress bar, or the picture when the event has no video.
func (u *UI) layoutEvent(gtx layout.Context) layout.Dimensions {
	fill(gtx, colBlack)
	size := gtx.Constraints.Max
	c := u.ev.clip
	if c == nil {
		img := u.eventSnap(u.ev.e)
		if img != nil {
			widget.Image{Src: u.thumbCache("event:" + u.ev.e.ID).get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		}
		layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{} // as wide as the text
				return panel(gtx, colorAlpha(colBlack, 170), 8, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, u.label(unit.Sp(14), colTextDim, "No video for this event").Layout)
				})
			})
		})
		return layout.Dimensions{Size: size}
	}
	if u.ev.play.Clicked(gtx) {
		u.toggleClip()
	}
	for {
		e, ok := u.ev.seek.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick && u.ev.barWidth > 0 {
			u.seekClip(float64(e.Position.X) / float64(u.ev.barWidth))
		}
	}
	if img := c.Frame(); img != nil {
		widget.Image{Src: u.ev.video.get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	state := c.State()
	switch state {
	case video.ClipLoading:
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(36), gtx.Dp(36)))
			l := material.Loader(u.th)
			l.Color = colAccent
			return l.Layout(gtx)
		})
	case video.ClipFailed:
		layout.Center.Layout(gtx, u.label(unit.Sp(15), colText, "Couldn't play the clip: "+friendly(c.Err())).Layout)
	}
	if state == video.ClipPlaying || state == video.ClipLoading {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(250 * time.Millisecond)}) // the time moves on
	}
	u.layoutClipBar(gtx, c, state)
	return layout.Dimensions{Size: size}
}

// layoutClipBar: play/pause, time and a progress bar to click on.
func (u *UI) layoutClipBar(gtx layout.Context, c Clip, state video.ClipState) {
	size := gtx.Constraints.Max
	top := size.Y - gtx.Dp(72)
	paint.LinearGradientOp{Stop1: f32.Pt(0, float32(top)), Stop2: f32.Pt(0, float32(size.Y)), Color2: colorAlpha(colBlack, 190)}.Add(gtx.Ops)
	g := clip.Rect{Min: image.Pt(0, top), Max: size}.Push(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	g.Pop()
	rowH := gtx.Dp(40)
	defer op.Offset(image.Pt(0, size.Y-rowH-gtx.Dp(12))).Push(gtx.Ops).Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(size.X, rowH), Max: image.Pt(size.X, rowH)}
	ic := icPlay
	switch state {
	case video.ClipPlaying, video.ClipLoading:
		ic = icPause
	case video.ClipEnded:
		ic = icReplay
	}
	layout.Inset{Left: 12, Right: 20}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return iconButton(gtx, &u.ev.play, ic, colText, 24) }),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Rigid(u.label(unit.Sp(13), colText, fmtDur(c.Position())+" / "+fmtDur(c.Duration())).Layout),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Max.X, gtx.Dp(24)
				u.ev.barWidth = w
				area := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
				u.ev.seek.Add(gtx.Ops)
				area.Pop()
				track := gtx.Dp(5)
				y := (h - track) / 2
				paint.FillShape(gtx.Ops, colorAlpha(colText, 60), clip.UniformRRect(image.Rect(0, y, w, y+track), track/2).Op(gtx.Ops))
				if d := c.Duration(); d > 0 {
					fw := int(float64(w) * min(float64(c.Position())/float64(d), 1))
					paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rect(0, y, fw, y+track), track/2).Op(gtx.Ops))
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
		)
	})
}
