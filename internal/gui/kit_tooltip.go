package gui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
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
	lbl := u.text(tsCaption, colorAlpha(colText, uint8(255*alpha)), tip)
	lm := op.Record(gtx.Ops)
	ld := layout.Inset{Top: 6, Bottom: 6, Left: 10, Right: 10}.Layout(gtx, lbl.Layout)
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
	off := op.Offset(at).Push(gtx.Ops)
	rect := image.Rectangle{Max: ld.Size}
	paint.FillShape(gtx.Ops, colorAlpha(colControlPressed, uint8(250*alpha)), clip.UniformRRect(rect, gtx.Dp(rControl)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colorAlpha(colSeparator, uint8(255*alpha)), clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(rControl)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	lc.Add(gtx.Ops)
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

func materialLoader(u *UI, c color.NRGBA) material.LoaderStyle {
	l := material.Loader(u.th)
	l.Color = c
	return l
}
