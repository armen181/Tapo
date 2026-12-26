package gui

import (
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

const tipDelay = 500 * time.Millisecond

// tipState is the one tooltip that may show.
type tipState struct {
	owner     *widget.Clickable
	text      string
	since     time.Time         // hover or focus began
	shown     bool              // drawn this frame
	wasShown  bool              // drawn in the last frame (Esc is read before drawing)
	dismissed *widget.Clickable // Esc hid this owner's tip until it's left
	over      bool              // the pointer is over the tip itself
	fade      fade
	hoverTag  bool
}

// tooltip shows tip for b after 500 ms of hover, or at once when b has the
// keyboard focus; it stays while the pointer is over b or the tip.
func (u *UI) tooltip(gtx layout.Context, b *widget.Clickable, tip string, side TipSide, size image.Point) {
	u.trackOrigin(gtx, b, size)
	t := &u.tip
	if t.owner == b {
		for {
			ev, ok := gtx.Event(pointer.Filter{Target: &t.hoverTag, Kinds: pointer.Enter | pointer.Leave})
			if !ok {
				break
			}
			if e, ok := ev.(pointer.Event); ok {
				t.over = e.Kind == pointer.Enter
			}
		}
	}
	kbd := u.focusable(gtx, b)
	if !b.Hovered() && !kbd && !(t.owner == b && t.over) {
		if t.owner == b {
			*t = tipState{}
		}
		return
	}
	now := u.d.Now()
	if t.owner != b {
		*t = tipState{owner: b, text: tip, since: now}
	}
	if t.dismissed == b {
		return
	}
	if !kbd && now.Sub(t.since) < tipDelay {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(t.since.Add(tipDelay).Sub(now))})
		return
	}
	t.shown = true
	t.fade.set(true, gtx.Now)
	alpha := t.fade.value(gtx, 150*time.Millisecond, u.reduceMotion())
	m := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{} // sized to its text, whatever the button was given
	lbl := u.text(tsCaption, colText, tip)
	lm := op.Record(gtx.Ops)
	ld := layout.Inset{Top: 5, Bottom: 5, Left: 9, Right: 9}.Layout(gtx, lbl.Layout)
	lc := lm.Stop()
	gap := gtx.Dp(6)
	var at image.Point
	switch side {
	case TipAbove:
		at = image.Pt((size.X-ld.Size.X)/2, -ld.Size.Y-gap)
	case TipRight:
		at = image.Pt(size.X+gap, (size.Y-ld.Size.Y)/2)
	case TipLeft:
		at = image.Pt(-ld.Size.X-gap, (size.Y-ld.Size.Y)/2)
	default:
		at = image.Pt((size.X-ld.Size.X)/2, size.Y+gap)
	}
	// Keep it in the window (where the button is, is known from the
	// pointer once it has been over it).
	if wa := u.anim(b); wa.hasOrigin {
		mg := gtx.Dp(8)
		wp := wa.origin.Add(at)
		win := u.winSize
		if wp.X+ld.Size.X > win.X-mg {
			at.X -= wp.X + ld.Size.X - (win.X - mg)
		}
		if wp.X < mg {
			at.X += mg - wp.X
		}
		if wp.Y+ld.Size.Y > win.Y-mg {
			at.Y = -ld.Size.Y - gap
		}
		if wa.origin.Y+at.Y < mg {
			at.Y = size.Y + gap
		}
	}
	off := op.Offset(at).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, alpha)
	rect := image.Rectangle{Max: ld.Size}
	u.shadow(gtx, ld.Size, 6, u.shadowSm())
	paint.FillShape(gtx.Ops, colElevated, clip.UniformRRect(rect, gtx.Dp(6)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colSeparator, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(6)).Path(gtx.Ops), Width: float32(hairline(gtx))}.Op())
	lc.Add(gtx.Ops)
	opa.Pop()
	area := clip.Rect(rect).Push(gtx.Ops)
	event.Op(gtx.Ops, &t.hoverTag)
	area.Pop()
	off.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

// dismissTip hides a showing tooltip (Esc); false if none was showing.
func (u *UI) dismissTip() bool {
	if !(u.tip.shown || u.tip.wasShown) || u.tip.owner == nil {
		return false
	}
	u.tip.dismissed, u.tip.shown, u.tip.wasShown = u.tip.owner, false, false
	u.redraw()
	return true
}

// trackOrigin learns where a control is in the window from the pointer
// passing over it (Gio doesn't say where a widget is drawn): the window
// position of the pointer minus its position in the control.
func (u *UI) trackOrigin(gtx layout.Context, tag any, size image.Point) {
	wa := u.anim(tag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: wa, Kinds: pointer.Move | pointer.Enter | pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			at := u.lastPtr
			if e.Kind == pointer.Press {
				at = u.lastPress
			}
			wa.origin, wa.hasOrigin = at.Sub(e.Position.Round()), true
		}
	}
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, wa)
}
