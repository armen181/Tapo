package gui

import (
	"image"
	"image/color"
	"math"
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
	Danger      // red text on a neutral fill; never the default action
	Destructive // white on red: the default button of a destructive alert
)

// BtnOpts configures a button.
type BtnOpts struct {
	Variant        Variant
	Icon           *Icon
	Trail          *Icon // after the label (a pop-up's chevron)
	Busy, Disabled bool
	Small          bool // 28 dp (32 dp to click)
	Large          bool // 40 dp (sign-in, alerts)
	Wide           bool // as wide as the space it gets
}

// hoverDur is how long hover fills take to fade in or out.
const hoverDur = 120 * time.Millisecond

// pressScale animates a control's press: it shrinks to s while pressed.
func (u *UI) pressScale(gtx layout.Context, a *widgetAnim, pressed bool, s float32) float32 {
	if !a.Press.init {
		a.Press.snap(1)
	}
	if pressed {
		a.Press.set(s)
	} else {
		a.Press.set(1)
	}
	return a.Press.value(gtx, springSnappy, u.reduceMotion())
}

// scaled draws c (recorded at size) scaled by s around its centre.
func scaledCall(gtx layout.Context, c op.CallOp, size image.Point, s float32) {
	if s == 1 {
		c.Add(gtx.Ops)
		return
	}
	ctr := f32.Pt(float32(size.X)/2, float32(size.Y)/2)
	defer op.Affine(f32.AffineId().Scale(ctr, f32.Pt(s, s))).Push(gtx.Ops).Pop()
	c.Add(gtx.Ops)
}

// button is a capsule text button with an optional leading icon. Hover
// fades its fill in; a press shrinks it a little.
func (u *UI) button(gtx layout.Context, b *widget.Clickable, label string, o BtnOpts) layout.Dimensions {
	if o.Disabled || o.Busy {
		gtx = gtx.Disabled()
	}
	h, pad, ts := unit.Dp(32), unit.Dp(14), tsCallout
	if o.Small {
		h, pad = 28, 12
	}
	if o.Large {
		h, pad, ts = 40, 20, tsHeadline
	}
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// Inside Layout the clickable has read this frame's pointer events.
		a.Hover.set(b.Hovered() && gtx.Enabled(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		scale := u.pressScale(gtx, a, b.Pressed() && gtx.Enabled(), 0.97)
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		rest, hover, pressed, fg := u.buttonColors(o, gtx.Enabled())
		bg := lerpColor(rest, hover, hv)
		if b.Pressed() && gtx.Enabled() {
			bg = pressed
		}
		hp := gtx.Dp(h)
		minW := hp
		if o.Wide {
			minW = gtx.Constraints.Max.X
		}
		gtx.Constraints.Min = image.Pt(minW, hp)
		gtx.Constraints.Max.Y = hp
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
							return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.activity(gtx, 16, fg) })
						case o.Icon != nil:
							return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.icon(gtx, o.Icon, 16, fg, false)
							})
						}
						return layout.Dimensions{}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						// The label truncates; the icons keep their room.
						if o.Icon != nil || o.Busy {
							gtx.Constraints.Max.X -= gtx.Dp(16 + 6)
						}
						if o.Trail != nil {
							gtx.Constraints.Max.X -= gtx.Dp(14 + 6)
						}
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X, 0)
						return u.text(ts, fg, label).Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if o.Trail == nil {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.icon(gtx, o.Trail, 14, fg, false)
						})
					}),
				)
			})
		})
		content := m.Stop()
		look := image.Pt(dims.Size.X, hp)
		hit := max(hp, gtx.Dp(32))
		off := op.Offset(image.Pt(0, (hit-hp)/2)).Push(gtx.Ops)
		mm := op.Record(gtx.Ops)
		rect := image.Rectangle{Max: look}
		if bg.A != 0 {
			paint.FillShape(gtx.Ops, bg, clip.UniformRRect(rect, hp/2).Op(gtx.Ops))
		}
		content.Add(gtx.Ops)
		scaledCall(gtx, mm.Stop(), look, scale)
		u.focusRing(gtx, b, look, unit.Dp(float32(hp)/2/gtx.Metric.PxPerDp))
		off.Pop()
		return layout.Dimensions{Size: image.Pt(look.X, hit), Baseline: dims.Baseline}
	})
}

// buttonColors gives a button's fill at rest, hovered and pressed, and
// its text colour.
func (u *UI) buttonColors(o BtnOpts, enabled bool) (rest, hover, pressed, fg color.NRGBA) {
	switch o.Variant {
	case Primary:
		rest, fg = colAccent, colOnAccent
		hover = lerpColor(colAccent, pick(curPalette.Dark, rgb(0xFFFFFF), rgb(0x000000)), 0.12)
		pressed = lerpColor(colAccent, rgb(0x000000), 0.14)
	case Secondary:
		rest, hover, pressed, fg = colControl, colControlHover, colControlPressed, colText
	case Ghost:
		rest, hover, pressed, fg = colorAlpha(colControlHover, 0), colControlHover, colControlPressed, colText
	case Danger:
		rest, hover, pressed, fg = colControl, colControlHover, colControlPressed, colError
	case Destructive:
		rest, fg = colDangerFill, rgb(0xFFFFFF)
		hover = lerpColor(colDangerFill, rgb(0xFFFFFF), 0.1)
		pressed = lerpColor(colDangerFill, rgb(0x000000), 0.14)
	}
	if !enabled && !o.Busy {
		fg = colTextTertiary
		if o.Variant == Primary || o.Variant == Destructive {
			rest = colControl
		}
		hover, pressed = rest, rest
	}
	return rest, hover, pressed, fg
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
	OnVideo           bool    // white on a dark glass disc, for use over video
	Plain             bool    // no disc over video (inside a glass capsule)
	Size              unit.Dp // 0 → 32 dp
	Side              TipSide // where the tooltip goes
	Color             color.NRGBA
	Filled            bool    // the icon's filled variant
	Spin              float32 // the glyph's rotation in radians (a refresh in progress)
}

// iconBtn is a round icon button. Every icon button has a tooltip.
func (u *UI) iconBtn(gtx layout.Context, b *widget.Clickable, ic *Icon, tip string, o IconOpts) layout.Dimensions {
	if tip == "" && testing.Testing() {
		panic("iconBtn without a tooltip")
	}
	if o.Disabled {
		gtx = gtx.Disabled()
	}
	size := o.Size
	if size == 0 {
		size = 32
	}
	a := u.anim(b)
	dims := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(b.Hovered() && gtx.Enabled(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		scale := u.pressScale(gtx, a, b.Pressed() && gtx.Enabled(), 0.9)
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(tip).Add(gtx.Ops)
		semantic.SelectedOp(o.Toggled).Add(gtx.Ops)
		s := gtx.Dp(size)
		sz := image.Pt(s, s)
		fg := colText
		rest, hover := colorAlpha(colControlHover, 0), colControlHover
		switch {
		case o.OnVideo && o.Plain:
			fg = rgb(0xFFFFFF)
			rest, hover = color.NRGBA{255, 255, 255, 0}, color.NRGBA{255, 255, 255, 38}
		case o.OnVideo:
			fg = rgb(0xFFFFFF)
			rest, hover = colorAlpha(videoTint, 150), colorAlpha(videoTint, 200)
		}
		if o.Toggled {
			fg = colAccentText
			if o.OnVideo {
				fg = rgb(0xFFFFFF)
				rest, hover = colorAlpha(colAccent, 230), colAccent
			} else {
				rest, hover = colControlPressed, colControlPressed
			}
		}
		if o.Color.A != 0 && !o.Toggled {
			fg = o.Color
		}
		if !gtx.Enabled() {
			fg = colorAlpha(fg, 90)
		}
		bg := lerpColor(rest, hover, hv)
		m := op.Record(gtx.Ops)
		if bg.A != 0 {
			paint.FillShape(gtx.Ops, bg, clip.Ellipse{Max: sz}.Op(gtx.Ops))
		}
		is := s * 9 / 16
		off := op.Offset(image.Pt((s-is)/2, (s-is)/2)).Push(gtx.Ops)
		rot := op.Affine(f32.AffineId().Rotate(f32.Pt(float32(is)/2, float32(is)/2), o.Spin)).Push(gtx.Ops)
		drawIcon(gtx, ic, is, fg, o.Filled || o.Toggled)
		rot.Pop()
		off.Pop()
		scaledCall(gtx, m.Stop(), sz, scale)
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

// focusRing draws the keyboard focus ring around a shape of size with
// corner radius r when tag is keyboard-focused: 3 dp wide, settling from
// 6 dp out to 1 dp out over 180 ms as the control takes the focus.
func (u *UI) focusRing(gtx layout.Context, tag event.Tag, size image.Point, r unit.Dp) {
	a := u.anim(tag)
	on := u.focusable(gtx, tag)
	a.Focus.set(on, gtx.Now)
	if !on {
		return
	}
	u.ringTag = tag
	t := a.Focus.value(gtx, 180*time.Millisecond, u.reduceMotion())
	w := float32(gtx.Dp(3))
	gap := lerp(float32(gtx.Dp(6)), float32(gtx.Dp(1)), t)
	off := int(gap + w/2 + 0.5)
	rect := image.Rectangle{Min: image.Pt(-off, -off), Max: size.Add(image.Pt(off, off))}
	// Deferred: a clickable clips its content to its own size, which would
	// cut the ring off; deferred ops keep the position but not the clip,
	// and draw on top (the focused control is never hidden, WCAG 2.4.11).
	m := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, colFocus, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(r)+off).Path(gtx.Ops), Width: w}.Op())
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
	u.menuGhost.drawn = false
	u.signin.looped = false
	u.toastLift = 0 // the camera view and event player set it again
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.ptrTag, Kinds: pointer.Press | pointer.Move | pointer.Drag})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		u.lastPtr = e.Position.Round()
		if e.Kind == pointer.Press {
			u.kbd, u.pressedThisFrame = false, true
			u.lastPress = u.lastPtr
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

// fade animates between hidden (0) and shown (1). Reversing mid-way
// continues from where it is.
type fade struct {
	on bool
	at time.Time     // when the current run started; zero: no animation
	d  time.Duration // the duration it was last drawn with
}

func (f *fade) set(on bool, now time.Time) {
	if f.on == on {
		return
	}
	if f.at.IsZero() || f.d <= 0 {
		f.on, f.at = on, now
		return
	}
	// Where the old run is now, as an amount shown…
	t := min(max(float32(now.Sub(f.at))/float32(f.d), 0), 1)
	v := easeOutCubic(t)
	if !f.on {
		v = 1 - v
	}
	// …and the point of the new run that shows the same amount.
	target := v
	if !on {
		target = 1 - v
	}
	tt := 1 - float32(math.Cbrt(float64(1-min(max(target, 0), 1))))
	f.on, f.at = on, now.Add(-time.Duration(tt*float32(f.d)))
}

// value is the current amount shown, easing out over d; instant when
// reduce (Reduce motion) is set.
// running reports a run still in progress at now (as last drawn).
func (f *fade) running(now time.Time) bool {
	return !f.at.IsZero() && f.d > 0 && now.Sub(f.at) < f.d
}

func (f *fade) value(gtx layout.Context, d time.Duration, reduce bool) float32 {
	f.d = d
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
	e := easeOutCubic(t)
	gtx.Execute(op.InvalidateCmd{})
	if f.on {
		return e
	}
	return 1 - e
}

func (u *UI) reduceMotion() bool { return u.d.Settings.ReduceMotion }

// glassButton is a small capsule for use over video: white text on
// translucent white (video is dark in both appearances).
func (u *UI) glassButton(gtx layout.Context, b *widget.Clickable, label string) layout.Dimensions {
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		a.Hover.set(b.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		gtx.Constraints.Min = image.Point{}
		m := op.Record(gtx.Ops)
		d := layout.Inset{Left: gap3, Right: gap3, Top: 5, Bottom: 5}.Layout(gtx, u.text(tsCallout, rgb(0xFFFFFF), label).Layout)
		c := m.Stop()
		d.Size.Y = max(d.Size.Y, gtx.Dp(28))
		paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, uint8(28 + 22*hv)}, clip.UniformRRect(image.Rectangle{Max: d.Size}, d.Size.Y/2).Op(gtx.Ops))
		c.Add(gtx.Ops)
		u.focusRing(gtx, b, d.Size, unit.Dp(float32(d.Size.Y)/2/gtx.Metric.PxPerDp))
		return d
	})
}
