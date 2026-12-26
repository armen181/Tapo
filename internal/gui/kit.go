package gui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

// The kit: every screen builds on these components (spec "Components").

// Variant is a button's role.
type Variant int

const (
	Primary Variant = iota
	Secondary
	Ghost
	Danger // never the default action
)

// BtnOpts configures a button.
type BtnOpts struct {
	Variant        Variant
	Icon           *widget.Icon
	Trail          *widget.Icon // after the label (a dropdown's chevron)
	Busy, Disabled bool
	Small          bool // 32 dp instead of 40 dp
	Wide           bool // as wide as the space it gets
}

// button is a text button with an optional leading icon.
func (u *UI) button(gtx layout.Context, b *widget.Clickable, label string, o BtnOpts) layout.Dimensions {
	if o.Disabled || o.Busy {
		gtx = gtx.Disabled()
	}
	h, pad := unit.Dp(40), unit.Dp(16)
	if o.Small {
		h, pad = 32, 12
	}
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		bg, fg, border := u.buttonColors(o, b, gtx.Enabled())
		minW := gtx.Dp(h)
		if o.Wide {
			minW = gtx.Constraints.Max.X
		}
		gtx.Constraints.Min = image.Pt(minW, gtx.Dp(h))
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if !o.Wide {
				gtx.Constraints.Min.X = 0
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case o.Busy:
							return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.spinnerColor(gtx, 16, fg) })
						case o.Icon != nil:
							return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
								return o.Icon.Layout(gtx, fg)
							})
						}
						return layout.Dimensions{}
					}),
					layout.Rigid(u.text(tsLabel, fg, label).Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if o.Trail == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
							return o.Trail.Layout(gtx, fg)
						})
					}),
				)
			})
		})
		content := m.Stop()
		r := gtx.Dp(rButton)
		rect := image.Rectangle{Max: dims.Size}
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(rect, r).Op(gtx.Ops))
		if border.A != 0 {
			paint.FillShape(gtx.Ops, border, clip.Stroke{Path: clip.UniformRRect(rect, r).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		}
		content.Add(gtx.Ops)
		u.focusRing(gtx, b, dims.Size, rButton)
		return dims
	})
}

func (u *UI) buttonColors(o BtnOpts, b *widget.Clickable, enabled bool) (bg, fg, border color.NRGBA) {
	hover, press := b.Hovered() && enabled, b.Pressed() && enabled
	switch o.Variant {
	case Primary:
		bg, fg = colAccent, colOnAccent
		if hover {
			bg = rgb(0x45D3C4)
		}
		if press {
			bg = rgb(0x23A99B)
		}
	case Secondary, Danger:
		bg, fg, border = colControl, colText, colSeparator
		if o.Variant == Danger {
			fg = colError
		}
		if hover {
			bg = colControlPressed
		}
	case Ghost:
		fg = colText
		if hover {
			bg = colControl
		}
		if press {
			bg = colControlPressed
		}
	}
	if !enabled && !o.Busy {
		fg = colTextTertiary
		if o.Variant == Primary {
			bg = colControl
		}
	}
	return bg, fg, border
}

// TipSide is where a tooltip shows relative to its button.
type TipSide int

const (
	TipBelow TipSide = iota
	TipAbove
	TipRight
	TipLeft
)

// IconOpts configures an icon button.
type IconOpts struct {
	Toggled, Disabled bool
	OnVideo           bool    // a dark disc behind the icon, for use over video
	Size              unit.Dp // 0 → 40 dp
	Side              TipSide // where the tooltip goes
	Color             color.NRGBA
}

// iconBtn is a round icon button. Every icon button has a tooltip.
func (u *UI) iconBtn(gtx layout.Context, b *widget.Clickable, ic *widget.Icon, tip string, o IconOpts) layout.Dimensions {
	if tip == "" && testing.Testing() {
		panic("iconBtn without a tooltip")
	}
	if o.Disabled {
		gtx = gtx.Disabled()
	}
	size := o.Size
	if size == 0 {
		size = 40
	}
	dims := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(tip).Add(gtx.Ops)
		semantic.SelectedOp(o.Toggled).Add(gtx.Ops)
		s := gtx.Dp(size)
		sz := image.Pt(s, s)
		var bg color.NRGBA
		fg := colText
		if o.Color.A != 0 {
			fg = o.Color
		}
		switch {
		case o.Toggled:
			bg, fg = colControlPressed, colAccentText
		case o.OnVideo:
			bg = color.NRGBA{A: 0x73}
		}
		if b.Hovered() && gtx.Enabled() {
			if o.OnVideo && !o.Toggled {
				bg = color.NRGBA{A: 0xA6}
			} else {
				bg = colControl
				if o.Toggled {
					bg = colControlPressed
				}
			}
		}
		if !gtx.Enabled() {
			fg = colTextTertiary
		}
		if bg.A != 0 {
			paint.FillShape(gtx.Ops, bg, clip.Ellipse{Max: sz}.Op(gtx.Ops))
		}
		is := s * 11 / 20
		off := op.Offset(image.Pt((s-is)/2, (s-is)/2)).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(image.Pt(is, is))
		ic.Layout(gtx, fg)
		off.Pop()
		u.focusRing(gtx, b, sz, size/2)
		return layout.Dimensions{Size: sz}
	})
	u.tooltip(gtx, b, tip, o.Side, dims.Size)
	return dims
}

// vcenter lays w out at its natural height, centred vertically within
// the minimum height, at the left. (layout.W keeps the minimum height for
// the child, so a label would stretch and sit at the top instead.)
func vcenter(gtx layout.Context, w layout.Widget) layout.Dimensions {
	mn := gtx.Constraints.Min
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	d := w(gtx)
	c := m.Stop()
	sz := image.Pt(max(d.Size.X, mn.X), max(d.Size.Y, mn.Y))
	off := op.Offset(image.Pt(0, (sz.Y-d.Size.Y)/2)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: sz, Baseline: d.Baseline + (sz.Y-d.Size.Y)/2}
}

// scrimBehind darkens a picture behind text: full scrimAlpha over
// [solidFrom, solidTo] and a fade over fadeLen dp on the side towards the
// picture (above when the text is at the bottom, below when at the top).
func scrimBehind(gtx layout.Context, width, solidFrom, solidTo int, fadeLen unit.Dp, textAtBottom bool) {
	dark := color.NRGBA{A: uint8(255 * scrimAlpha)}
	f := gtx.Dp(fadeLen)
	var g paint.LinearGradientOp
	var fade image.Rectangle
	if textAtBottom {
		g = paint.LinearGradientOp{Stop1: f32.Pt(0, float32(solidFrom-f)), Color1: color.NRGBA{}, Stop2: f32.Pt(0, float32(solidFrom)), Color2: dark}
		fade = image.Rect(0, solidFrom-f, width, solidFrom)
	} else {
		g = paint.LinearGradientOp{Stop1: f32.Pt(0, float32(solidTo)), Color1: dark, Stop2: f32.Pt(0, float32(solidTo+f)), Color2: color.NRGBA{}}
		fade = image.Rect(0, solidTo, width, solidTo+f)
	}
	g.Add(gtx.Ops)
	st := clip.Rect(fade).Push(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	paint.FillShape(gtx.Ops, dark, clip.Rect{Min: image.Pt(0, solidFrom), Max: image.Pt(width, solidTo)}.Op())
}

// semanticButton labels a clickable area for assistive technology.
func semanticButton(gtx layout.Context, label string) {
	semantic.Button.Add(gtx.Ops)
	semantic.LabelOp(label).Add(gtx.Ops)
}

// focusTo moves the keyboard focus to tag. A focus the app moves itself
// (a menu's first item, a dialog's default button) doesn't count as
// keyboard focus: it shows a ring only if the keyboard was in use already.
func (u *UI) focusTo(gtx layout.Context, tag event.Tag) {
	gtx.Execute(key.FocusCmd{Tag: tag})
	u.expectFocus = tag
}

// focusable reports whether tag has the keyboard focus and got it from the
// keyboard (a mouse press hides focus rings until the next key).
func (u *UI) focusable(gtx layout.Context, tag event.Tag) bool {
	if !gtx.Focused(tag) {
		return false
	}
	if tag != u.lastFocused {
		u.lastFocused = tag
		if tag == u.expectFocus {
			u.expectFocus = nil // moved by the app: the keyboard state stays
		} else {
			u.kbd = !u.pressedThisFrame
		}
	}
	return u.kbd
}

// focusRing draws the 2 dp focus ring 2 dp outside a shape of size with
// corner radius r, when tag is keyboard-focused.
func (u *UI) focusRing(gtx layout.Context, tag event.Tag, size image.Point, r unit.Dp) {
	if !u.focusable(gtx, tag) {
		return
	}
	u.ringTag = tag
	w, off := gtx.Dp(2), gtx.Dp(3) // the stroke is centred 3 dp out: it covers 2–4 dp
	rect := image.Rectangle{Min: image.Pt(-off, -off), Max: size.Add(image.Pt(off, off))}
	// Deferred: a clickable clips its content to its own size, which would
	// cut the ring off; deferred ops keep the position but not the clip,
	// and draw on top (the focused control is never hidden, WCAG 2.4.11).
	m := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, colFocus, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(r)+off).Path(gtx.Ops), Width: float32(w)}.Op())
	op.Defer(gtx.Ops, m.Stop())
}

// beginInput reads the window-wide pointer observer (a mouse press means
// focus rings hide) and resets per-frame state.
func (u *UI) beginInput(gtx layout.Context) {
	u.pressedThisFrame = false
	u.ringTag = nil
	u.typing, u.typingNext = u.typingNext, false
	u.lastTexts = u.lastTexts[:0]
	u.tip.wasShown, u.tip.shown = u.tip.shown, false
	u.menu.drawn = false
	if u.refocus != nil {
		u.focusTo(gtx, u.refocus)
		u.refocus = nil
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.ptrTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.kbd, u.pressedThisFrame = false, true
		}
	}
}

// endInput lays the pass-through pointer observer over the whole window.
func (u *UI) endInput(gtx layout.Context) {
	u.pruneAnims()
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.ptrTag)
}

// fade animates between hidden (0) and shown (1).
type fade struct {
	on bool
	at time.Time // when it last changed; zero: no animation
}

func (f *fade) set(on bool, now time.Time) {
	if f.on != on {
		f.on, f.at = on, now
	}
}

// value is the current amount shown, easing out over d; instant when
// reduce (Reduce motion) is set.
func (f *fade) value(gtx layout.Context, d time.Duration, reduce bool) float32 {
	target := float32(0)
	if f.on {
		target = 1
	}
	if reduce || f.at.IsZero() || d <= 0 {
		return target
	}
	t := float32(gtx.Now.Sub(f.at)) / float32(d)
	if t >= 1 {
		return target
	}
	t = max(t, 0)
	e := 1 - (1-t)*(1-t)*(1-t)
	gtx.Execute(op.InvalidateCmd{})
	if f.on {
		return e
	}
	return 1 - e
}

func (u *UI) reduceMotion() bool { return u.d.Settings.ReduceMotion }

// spinnerColor is a progress ring (a still ring with Reduce motion).
func (u *UI) spinnerColor(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	s := gtx.Dp(size)
	gtx.Constraints = layout.Exact(image.Pt(s, s))
	if u.reduceMotion() {
		paint.FillShape(gtx.Ops, c, clip.Stroke{Path: clip.Ellipse{Max: image.Pt(s, s)}.Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
		return layout.Dimensions{Size: image.Pt(s, s)}
	}
	l := materialLoader(u, c)
	return l.Layout(gtx)
}
