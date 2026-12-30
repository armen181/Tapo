package gui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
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

	glass      backdrop         // the blurred clip behind the transport
	paneOrigin image.Point      // where the detail pane is in the window
	videoWin   image.Rectangle  // the video, in the window, last frame (tests)
	tV         float32          // the transport's visibility last frame (tests)
	full       bool             // the clip is fullscreen (F or a double-click), not just the window
	newer      widget.Clickable // the toolbar's ↑
	older      widget.Clickable // the toolbar's ↓
	replay     widget.Clickable // after the clip ends
	next       widget.Clickable // after the clip ends: the older event
	clickV     gesture.Click    // a double-click on the clip: fullscreen
	hoverTag   bool             // pointer moves over the clip
	lastMove   time.Time        // the transport hides overlayHide after this while playing
	tFade      fade
	barHover   bool // the seek bar's hover area's tag
	barOver    bool // the pointer is over the seek bar
	barX       int  // where, in the bar
}

// neighbourEvent is the event dir steps from the shown one in the
// (filtered) list: -1 newer, +1 older; nil past the ends.
func (u *UI) neighbourEvent(dir int) *tapo.Event {
	shown := u.evs.shown
	cur := u.ev.e.ID
	if u.screen == ScreenEvents {
		cur = u.evs.sel
	}
	for i, e := range shown {
		if e.ID == cur {
			if j := i + dir; j >= 0 && j < len(shown) {
				return &shown[j]
			}
			return nil
		}
	}
	if u.screen != ScreenEvents || len(shown) == 0 {
		return nil
	}
	if cur == "" || u.ev.e.ID != cur {
		if dir > 0 {
			return &shown[0] // nothing selected: ↓ starts at the top
		}
		return nil
	}
	// The selection isn't in the list (a filter hides it): its neighbours
	// in time.
	if dir > 0 {
		for i := range shown {
			if shown[i].Time.Before(u.ev.e.Time) {
				return &shown[i]
			}
		}
		return nil
	}
	for i := len(shown) - 1; i >= 0; i-- {
		if shown[i].Time.After(u.ev.e.Time) {
			return &shown[i]
		}
	}
	return nil
}

// focusEventRow moves the keyboard focus to the next (+1) or previous (-1)
// row of the narrow Events list (or the first row when none has it).
func (u *UI) focusEventRow(gtx layout.Context, dir int) {
	shown := u.evs.shown
	if len(shown) == 0 {
		return
	}
	j := 0
	for i, e := range shown {
		if gtx.Focused(u.rowButton(e.ID)) {
			j = min(max(i+dir, 0), len(shown)-1)
		}
	}
	u.kbd = true
	u.evs.show = shown[j].ID
	u.focusTo(gtx, u.rowButton(shown[j].ID))
	u.redraw()
}

// olderEvent is the event after the shown one in the list (nil at the end).
func (u *UI) olderEvent() *tapo.Event { return u.neighbourEvent(1) }

// stepEvent shows the newer (-1) or older (+1) event and plays it.
func (u *UI) stepEvent(dir int) bool {
	n := u.neighbourEvent(dir)
	if n == nil {
		return false
	}
	e := *n
	if u.screen == ScreenEvents {
		u.evs.show = e.ID
		u.selectEvent(e)
	} else {
		u.leaveEvent()
		u.ev.e, u.evs.sel = e, e.ID
		u.evs.markSeen(e.ID)
		u.enterEvent()
		u.redraw()
	}
	return true
}

// eventStepKeys: ↑/↓ (and K/J) step through the events without a focused
// row (read after the screen: a focused row keeps its own keys).
func (u *UI) eventStepKeys(gtx layout.Context) {
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameUpArrow}, key.Filter{Name: key.NameDownArrow}, key.Filter{Name: "J"}, key.Filter{Name: "K"})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || u.modal() || u.typing {
			continue
		}
		dir := 0
		switch e.Name {
		case key.NameUpArrow:
			dir = -1
		case key.NameDownArrow:
			dir = 1
		case "K":
			if u.singleKeysOn() {
				dir = -1
			}
		case "J":
			if u.singleKeysOn() {
				dir = 1
			}
		}
		if dir == 0 {
			continue
		}
		if u.screen == ScreenEvents && !eventsSplit(u.winW) {
			u.focusEventRow(gtx, dir) // no player here: move through the rows
		} else {
			u.stepEvent(dir)
		}
	}
}

// OpenEvent shows one event: beside the Events list on wide windows, else
// on its own screen.
func (u *UI) OpenEvent(e tapo.Event) {
	v := &u.evs
	v.markSeen(e.ID)
	if !v.matches(e) { // opened from elsewhere: the list's filters mustn't hide it
		v.filter, v.kind = "", kindAll
		if u.screen == ScreenEvents {
			u.reloadEvents()
		}
	}
	if u.screen != ScreenEvents {
		v.stale = true // not opened from the list: reload it on the way
	}
	if u.screen == ScreenEvent { // another event, e.g. from a notification
		u.leaveEvent()
		u.ev.e, v.sel = e, e.ID
		u.enterEvent()
		u.redraw()
		return
	}
	if eventsSplit(u.winW) {
		u.setScreen(ScreenEvents)
		v.show = e.ID
		u.selectEvent(e)
		return
	}
	u.ev.e, v.sel = e, e.ID
	u.setScreen(ScreenEvent)
}

// selectEvent plays an event beside the list (split view).
func (u *UI) selectEvent(e tapo.Event) {
	u.evs.markSeen(e.ID)
	u.leaveEvent()
	u.ev.e = e
	u.evs.sel = e.ID
	u.enterEvent()
	u.redraw()
}

func (u *UI) enterEvent() {
	u.ev.lastMove = u.d.Now() // the transport shows at first
	if u.ev.e.Clip != nil && u.d.NewClip != nil {
		if c := u.d.NewClip(u.ev.e); c != nil {
			u.ev.clip = c
			c.Play()
		}
	}
	if u.ev.full && u.ev.clip == nil { // a fullscreen clip, then an event without one
		u.setFullscreen(false)
	}
}

// toggleClipFullscreen shows the clip alone, window-fullscreen, or ends it.
func (u *UI) toggleClipFullscreen() {
	on := !(u.fullscreen && u.ev.full)
	u.setFullscreen(on)
	u.ev.full = on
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
	case video.ClipFailed:
		u.reopenClip()
	default:
		c.Play()
	}
}

// reopenClip plays a clip that failed again, from where it stopped, at a new
// address: the old one carries the session of when it was opened, which may
// have expired.
func (u *UI) reopenClip() {
	old := u.ev.clip
	c := u.d.NewClip(u.ev.e)
	if c == nil {
		old.Play()
		return
	}
	at := old.Position()
	old.Close()
	u.ev.clip = c
	c.Seek(at)
	c.Play()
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
		ev, ok := gtx.Event(key.Filter{Name: key.NameSpace}, key.Filter{Name: key.NameLeftArrow}, key.Filter{Name: key.NameRightArrow}, key.Filter{Name: "F"})
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || u.modal() || u.typing {
			continue
		}
		u.ev.lastMove = u.d.Now() // the transport shows what the key did
		switch e.Name {
		case key.NameSpace:
			u.toggleClip()
		case key.NameLeftArrow:
			u.seekBy(-5 * time.Second)
		case key.NameRightArrow:
			u.seekBy(5 * time.Second)
		case "F":
			if u.singleKeysOn() && u.ev.clip != nil {
				u.toggleClipFullscreen()
			}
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
	if u.ev.newer.Clicked(gtx) {
		u.stepEvent(-1)
	}
	if u.ev.older.Clicked(gtx) {
		u.stepEvent(1)
	}
	if u.ev.live.Clicked(gtx) {
		u.OpenCamera(u.ev.e.DeviceID)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if back {
		u.ev.paneOrigin = u.contentOrigin
	}
	e := u.ev.e
	k := eventKind(e)
	size := gtx.Constraints.Max
	var backBtn *widget.Clickable
	if back {
		backBtn = &u.ev.back
	}
	pad := gtx.Dp(gap3)
	headH := 0
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := u.toolbar(gtx, Toolbar{Title: k.Label + " at " + e.Camera, Subtitle: e.Time.Format("Monday 2 January, 15:04"), Back: backBtn, NoSidebarBtn: true,
				Trailing: func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.iconBtn(gtx, &u.ev.newer, icChevronUp, "Newer event (↑)", IconOpts{Disabled: u.neighbourEvent(-1) == nil})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.iconBtn(gtx, &u.ev.older, icChevronDown, "Older event (↓)", IconOpts{Disabled: u.neighbourEvent(1) == nil})
						}),
						layout.Rigid(layout.Spacer{Width: gap2}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &u.ev.live, "Open live view", BtnOpts{Variant: Secondary, Small: true, Icon: icCamera})
						}),
					)
				}})
			headH = d.Size.Y
			return d
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			// The details under the video when there's room for them.
			details := size.Y-headH >= gtx.Dp(560)
			detH := 0
			if details {
				detH = 4*gtx.Dp(44) + 2*pad
			}
			vh := gtx.Constraints.Max.Y - detH - pad
			vw := gtx.Constraints.Max.X - 2*pad
			vr := image.Rect(pad, 0, pad+vw, vh)
			u.ev.videoWin = vr.Add(u.ev.paneOrigin).Add(image.Pt(0, headH))
			vg := gtx
			vg.Constraints = layout.Exact(vr.Size())
			off := op.Offset(vr.Min).Push(gtx.Ops)
			cl := clip.UniformRRect(image.Rectangle{Max: vr.Size()}, gtx.Dp(rGroup)).Push(gtx.Ops)
			u.layoutEvent(vg)
			cl.Pop()
			off.Pop()
			if details {
				dg := gtx
				dg.Constraints = layout.Exact(image.Pt(vw, detH-2*pad))
				layoutAt(dg, image.Pt(pad, vh+pad), func(gtx layout.Context) layout.Dimensions {
					dur := "No video"
					if e.Clip != nil {
						dur = fmtDur(e.Clip.Duration)
					}
					row := func(label, value string) layout.Widget {
						return func(gtx layout.Context) layout.Dimensions {
							return u.formRow(gtx, label, "", u.text(tsBody, colTextSecondary, value).Layout)
						}
					}
					return u.group(gtx, row("Camera", e.Camera), row("Time", e.Time.Format("Mon 2 Jan 2006, 15:04:05")), row("Kind", k.Label), row("Duration", dur))
				})
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}),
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
	if u.ev.replay.Clicked(gtx) {
		c.Seek(0)
		c.Play()
	}
	if u.ev.next.Clicked(gtx) {
		u.stepEvent(1)
		return layout.Dimensions{Size: size}
	}
	for { // a double-click toggles fullscreen
		e, ok := u.ev.clickV.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick && e.NumClicks == 2 {
			u.toggleClipFullscreen()
		}
	}
	for { // moves bring the transport back
		ev, ok := gtx.Event(pointer.Filter{Target: &u.ev.hoverTag, Kinds: pointer.Move | pointer.Enter})
		if !ok {
			break
		}
		if _, ok := ev.(pointer.Event); ok {
			u.ev.lastMove = u.d.Now()
		}
	}
	{
		st := clip.Rect{Max: size}.Push(gtx.Ops)
		u.ev.clickV.Add(gtx.Ops)
		pp := pointer.PassOp{}.Push(gtx.Ops)
		event.Op(gtx.Ops, &u.ev.hoverTag)
		pp.Pop()
		st.Pop()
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
	picRect := image.Rectangle{Max: size}
	if img := c.Frame(); img != nil {
		widget.Image{Src: u.ev.video.get(img), Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
		picRect = containRect(img.Bounds().Size(), size)
		if !u.d.Settings.ReduceTransparency {
			u.ev.glass.update(img, gtx.Now)
		}
	}
	state := c.State()
	switch state {
	case video.ClipLoading:
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 36, colTextSecondary) })
	case video.ClipFailed:
		layout.Center.Layout(gtx, u.text(tsBody, rgb(0xFFFFFF), "Couldn't play the clip: "+friendly(c.Err())).Layout) // on black in both appearances
	}
	if state == video.ClipPlaying || state == video.ClipLoading {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(250 * time.Millisecond)}) // the time moves on
	}
	if state == video.ClipEnded { // Replay, or go on to the older event
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: size}.Op())
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = image.Point{}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.glassButton(gtx, &u.ev.replay, "Replay") }),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if u.olderEvent() == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.glassButton(gtx, &u.ev.next, "Next event")
					})
				}),
			)
		})
	}
	// The transport hides overlayHide after the last move while playing.
	now := u.d.Now()
	show := state != video.ClipPlaying || u.ev.dragging || u.ev.barOver || now.Sub(u.ev.lastMove) < overlayHide ||
		u.d.Settings.KeepControls || u.kbd && (gtx.Focused(&u.ev.play))
	u.ev.tFade.set(show, gtx.Now)
	tv := u.ev.tFade.value(gtx, 180*time.Millisecond, u.reduceMotion())
	u.ev.tV = tv
	if tv > 0 {
		tg := gtx
		if !show {
			tg = gtx.Disabled()
		}
		opa := paint.PushOpacity(tg.Ops, tv)
		u.layoutTransport(tg, c, state, picRect)
		opa.Pop()
	}
	if left := u.ev.lastMove.Add(overlayHide).Sub(now); show && left > 0 && state == video.ClipPlaying { // else something else keeps it
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(left)})
	}
	return layout.Dimensions{Size: size}
}

// layoutTransport is the clip's glass transport over the bottom of the
// video: play/pause, the time, a scrubber (drag and let go to seek) and the
// length.
func (u *UI) layoutTransport(gtx layout.Context, c Clip, state video.ClipState, pic image.Rectangle) {
	size := gtx.Constraints.Max
	ic := icPlay
	switch state {
	case video.ClipPlaying, video.ClipLoading:
		ic = icPause
	case video.ClipEnded:
		ic = icReplay
	}
	w := min(size.X-gtx.Dp(24), gtx.Dp(560))
	h := gtx.Dp(40)
	at := image.Pt((size.X-w)/2, size.Y-h-gtx.Dp(12))
	if !u.ev.videoWin.Empty() { // toasts keep clear of the transport
		u.toastLift = u.winSize.Y - (u.ev.videoWin.Min.Y + at.Y) + gtx.Dp(gap3)
	}
	off := op.Offset(at).Push(gtx.Ops)
	defer off.Pop()
	u.videoGlass(gtx, &u.ev.glass, pic.Sub(at), image.Rectangle{Max: image.Pt(w, h)}, capsuleR(gtx, h))
	g := gtx
	g.Constraints = layout.Exact(image.Pt(w, h))
	white, dim := rgb(0xFFFFFF), color.NRGBA{255, 255, 255, 200}
	layout.Inset{Left: 4, Right: gap4}.Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tip := "Play (Space)"
				if ic == icPause {
					tip = "Pause (Space)"
				}
				return u.iconBtn(gtx, &u.ev.play, ic, tip, IconOpts{OnVideo: true, Plain: true, Side: TipAbove})
			}),
			layout.Rigid(layout.Spacer{Width: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, u.text(tsCaption, white, fmtDur(c.Position())).Layout)
			}),
			layout.Rigid(layout.Spacer{Width: gap3}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Max.X, gtx.Dp(32)
				u.ev.barWidth = w
				for {
					ev, ok := gtx.Event(pointer.Filter{Target: &u.ev.barHover, Kinds: pointer.Enter | pointer.Move | pointer.Leave | pointer.Cancel})
					if !ok {
						break
					}
					if e, ok := ev.(pointer.Event); ok {
						u.ev.barOver = e.Kind == pointer.Enter || e.Kind == pointer.Move
						u.ev.barX = int(e.Position.X)
					}
				}
				area := clip.Rect{Max: image.Pt(w, h)}.Push(gtx.Ops)
				semantic.LabelOp("Seek bar").Add(gtx.Ops)
				u.ev.seek.Add(gtx.Ops)
				pointer.CursorPointer.Add(gtx.Ops)
				pp := pointer.PassOp{}.Push(gtx.Ops)
				event.Op(gtx.Ops, &u.ev.barHover)
				pp.Pop()
				area.Pop()
				track := gtx.Dp(4)
				y := (h - track) / 2
				paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 70}, clip.UniformRRect(image.Rect(0, y, w, y+track), track/2).Op(gtx.Ops))
				frac := 0.0
				if d := c.Duration(); d > 0 {
					frac = min(float64(c.Position())/float64(d), 1)
				}
				if u.ev.dragging {
					frac = u.ev.dragFrac
				}
				fw := int(float64(w) * frac)
				paint.FillShape(gtx.Ops, white, clip.UniformRRect(image.Rect(0, y, fw, y+track), track/2).Op(gtx.Ops))
				th := gtx.Dp(12) // the thumb, bigger under the pointer
				if u.ev.barOver || u.ev.dragging {
					th = gtx.Dp(16)
				}
				tx := min(max(fw-th/2, 0), w-th)
				paint.FillShape(gtx.Ops, white, clip.Ellipse{Min: image.Pt(tx, (h-th)/2), Max: image.Pt(tx+th, (h+th)/2)}.Op(gtx.Ops))
				if u.ev.barOver && c.Duration() > 0 { // the time under the pointer, above the bar
					hx := min(max(u.ev.barX, 0), w)
					t := time.Duration(float64(c.Duration()) * float64(hx) / float64(w))
					m := op.Record(gtx.Ops)
					bg := gtx
					bg.Constraints.Min = image.Point{}
					bd := layout.Inset{Left: 8, Right: 8, Top: 3, Bottom: 3}.Layout(bg, u.text(tsCaption, white, fmtDur(t)).Layout)
					bc := m.Stop()
					at := image.Pt(hx-bd.Size.X/2, -bd.Size.Y-gtx.Dp(14))
					bo := op.Offset(at).Push(gtx.Ops)
					paint.FillShape(gtx.Ops, colorAlpha(videoTint, 230), clip.UniformRRect(image.Rectangle{Max: bd.Size}, bd.Size.Y/2).Op(gtx.Ops))
					bc.Add(gtx.Ops)
					bo.Pop()
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			layout.Rigid(layout.Spacer{Width: gap3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, u.text(tsCaption, dim, fmtDur(c.Duration())).Layout)
			}),
		)
	})
}
