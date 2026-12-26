package gui

import (
	"image"
	"time"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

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
	live     widget.Clickable // Open live view
	start    widget.Clickable // plays a clip that was stopped (the pane was hidden)
	seek     gesture.Drag
	barWidth int
	dragging bool    // the seek bar's thumb is held
	dragFrac float64 // where it is (0..1) while held
}

// OpenEvent shows one event: beside the Events list on wide windows, else
// on its own screen.
func (u *UI) OpenEvent(e tapo.Event) {
	if u.screen != ScreenEvents {
		u.evs.stale = true // not opened from the list: reload it on the way
	}
	if u.screen == ScreenEvent { // another event, e.g. from a notification
		u.leaveEvent()
		u.ev.e = e
		u.enterEvent()
		u.redraw()
		return
	}
	if eventsSplit(u.winW) {
		u.setScreen(ScreenEvents)
		u.selectEvent(e)
		return
	}
	u.ev.e = e
	u.setScreen(ScreenEvent)
}

// selectEvent plays an event beside the list (split view).
func (u *UI) selectEvent(e tapo.Event) {
	u.leaveEvent()
	u.ev.e = e
	u.evs.sel = e.ID
	u.enterEvent()
	u.redraw()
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

// seekBy moves the clip by d (clamped to the clip).
func (u *UI) seekBy(d time.Duration) {
	c := u.ev.clip
	if c == nil {
		return
	}
	t := c.Position() + d
	if dur := c.Duration(); dur > 0 && t > dur {
		t = dur
	}
	c.Seek(max(t, 0))
}

// playerKeys: Space plays/pauses, ← / → move 5 s (read after the screen,
// so a focused control keeps its own keys).
func (u *UI) playerKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameSpace}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || u.modal() || u.typing {
			continue
		}
		switch e.Name {
		case key.NameSpace:
			u.toggleClip()
		case key.NameLeftArrow:
			u.seekBy(-5 * time.Second)
		case key.NameRightArrow:
			u.seekBy(5 * time.Second)
		}
		u.redraw()
	}
}

// seekClip jumps to a fraction of the clip.
func (u *UI) seekClip(frac float64) {
	if c := u.ev.clip; c != nil {
		c.Seek(time.Duration(min(max(frac, 0), 1) * float64(c.Duration())))
	}
}

// layoutEventDetail is an event's header (back, what and when, Open live
// view) above its player.
func (u *UI) layoutEventDetail(gtx layout.Context, back bool) layout.Dimensions {
	if u.ev.back.Clicked(gtx) {
		u.Back()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if u.ev.live.Clicked(gtx) {
		u.OpenCamera(u.ev.e.DeviceID)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	e := u.ev.e
	k := eventKind(e)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: gap3, Right: gap3, Top: gap2, Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !back {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.iconBtn(gtx, &u.ev.back, icBack, "Back to events", IconOpts{})
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.text(tsHeadline, colText, k.Label+" at "+e.Camera).Layout),
							layout.Rigid(u.text(tsCaption, colTextSecondary, e.Time.Format("Mon 2 Jan, 15:04")).Layout),
						)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &u.ev.live, "Open live view", BtnOpts{Variant: Secondary, Small: true, Icon: icCamera})
					}),
				)
			})
		}),
		layout.Flexed(1, u.layoutEvent),
	)
}

// layoutEvent is the event player: the clip with play/pause and a
// progress bar, or the picture when the event has no video.
func (u *UI) layoutEvent(gtx layout.Context) layout.Dimensions {
	fill(gtx, colBlack)
	size := gtx.Constraints.Max
	c := u.ev.clip
	if c == nil {
		if u.ev.start.Clicked(gtx) {
			u.enterEvent()
		}
		img := u.eventSnap(u.ev.e)
		if img != nil {
			widget.Image{Src: u.thumbCache("event:" + u.ev.e.ID).get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		}
		if u.ev.e.Clip != nil && u.d.NewClip != nil { // stopped (the pane was hidden): play again
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.iconBtn(gtx, &u.ev.start, icPlay, "Play the clip", IconOpts{Size: 64, OnVideo: true})
			})
			return layout.Dimensions{Size: size}
		}
		layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: gap6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{} // as wide as the text
				return u.statusChip(gtx, Status{Label: "No video for this event", Icon: icInfo, Color: colTextSecondary})
			})
		})
		return layout.Dimensions{Size: size}
	}
	if u.ev.play.Clicked(gtx) {
		u.toggleClip()
	}
	for { // press or drag moves the thumb; letting go jumps there (one restart of the clip)
		e, ok := u.ev.seek.Update(gtx.Metric, gtx.Source, gesture.Horizontal)
		if !ok || u.ev.barWidth <= 0 {
			break
		}
		frac := min(max(float64(e.Position.X)/float64(u.ev.barWidth), 0), 1)
		switch e.Kind {
		case pointer.Press, pointer.Drag:
			u.ev.dragging, u.ev.dragFrac = true, frac
		case pointer.Release:
			if u.ev.dragging {
				u.seekClip(frac)
			}
			u.ev.dragging = false
		case pointer.Cancel:
			u.ev.dragging = false
		}
	}
	if img := c.Frame(); img != nil {
		widget.Image{Src: u.ev.video.get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
	}
	state := c.State()
	switch state {
	case video.ClipLoading:
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 36, colTextSecondary) })
	case video.ClipFailed:
		layout.Center.Layout(gtx, u.text(tsBody, colText, "Couldn't play the clip: "+friendly(c.Err())).Layout)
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
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tip := "Play (Space)"
				if ic == icPause {
					tip = "Pause (Space)"
				}
				return u.iconBtn(gtx, &u.ev.play, ic, tip, IconOpts{OnVideo: true, Side: TipAbove})
			}),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Rigid(u.text(tsCallout, colText, fmtDur(c.Position())+" / "+fmtDur(c.Duration())).Layout),
			layout.Rigid(layout.Spacer{Width: 14}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Max.X, gtx.Dp(32)
				u.ev.barWidth = w
				area := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
				semantic.LabelOp("Seek bar").Add(gtx.Ops)
				u.ev.seek.Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				area.Pop()
				track := gtx.Dp(6)
				y := (h - track) / 2
				paint.FillShape(gtx.Ops, colorAlpha(colText, 60), clip.UniformRRect(image.Rect(0, y, w, y+track), track/2).Op(gtx.Ops))
				frac := 0.0
				if d := c.Duration(); d > 0 {
					frac = min(float64(c.Position())/float64(d), 1)
				}
				if u.ev.dragging {
					frac = u.ev.dragFrac
				}
				fw := int(float64(w) * frac)
				paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rect(0, y, fw, y+track), track/2).Op(gtx.Ops))
				th := gtx.Dp(14) // the thumb
				tx := min(max(fw-th/2, 0), w-th)
				paint.FillShape(gtx.Ops, colText, clip.Ellipse{Min: image.Pt(tx, (h-th)/2), Max: image.Pt(tx+th, (h+th)/2)}.Op(gtx.Ops))
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
		)
	})
}
