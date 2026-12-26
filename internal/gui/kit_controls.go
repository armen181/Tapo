package gui

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"testing"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

// chip is a selectable capsule (filters, saved positions).
func (u *UI) chip(gtx layout.Context, b *widget.Clickable, label string, selected bool) layout.Dimensions {
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(b.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		bg, fg := lerpColor(colControl, colControlHover, hv), colText
		if selected {
			bg, fg = colAccent, colOnAccent
		}
		gtx.Constraints.Min = image.Pt(gtx.Dp(32), gtx.Dp(32))
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Center.Layout(gtx, u.text(tsCallout, fg, label).Layout)
		})
		cl := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		r := dims.Size.Y / 2
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(rect, r).Op(gtx.Ops))
		cl.Add(gtx.Ops)
		u.focusRing(gtx, b, dims.Size, unit.Dp(float32(r)/gtx.Metric.PxPerDp))
		return dims
	})
}

// Status is a state shown as icon + text + colour (never colour alone).
type Status struct {
	Label string
	Icon  *Icon
	Color color.NRGBA
	Pulse bool // the icon breathes (Live); still with Reduce motion
}

// statusChip shows a status on a dark glass pill (it sits on pictures and
// video, so it is dark in both appearances).
func (u *UI) statusChip(gtx layout.Context, s Status) layout.Dimensions {
	if s.Icon == nil && testing.Testing() {
		panic("status without an icon: " + s.Label)
	}
	ic := s.Color
	if s.Pulse && !u.reduceMotion() {
		ph := float64(gtx.Now.UnixMilli()%2000) / 2000
		ic.A = uint8(float64(ic.A) * (0.55 + 0.45*(0.5+0.5*math.Cos(ph*2*math.Pi))))
		u.loop(gtx)
	}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: gap2, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.Icon == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.icon(gtx, s.Icon, 12, ic, true)
				})
			}),
			layout.Rigid(u.text(tsCaption, rgb(0xFFFFFF), s.Label).Layout),
		)
	})
	cl := m.Stop()
	r := dims.Size.Y / 2
	paint.FillShape(gtx.Ops, colorAlpha(videoTint, 190), clip.UniformRRect(image.Rectangle{Max: dims.Size}, r).Op(gtx.Ops))
	cl.Add(gtx.Ops)
	return dims
}

// badgeText is a count for a badge: "1" … "99", then "99+".
func badgeText(n int) string {
	if n > 99 {
		return "99+"
	}
	return strconv.Itoa(n)
}

// badge draws w with a red count capsule at its top right (nothing when
// n is 0); it pops when the number changes.
func (u *UI) badge(gtx layout.Context, n int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if n <= 0 {
		return dims
	}
	key := &u.badgeKey
	a := u.anim(key)
	if u.badgeLast != n {
		if u.badgeLast != 0 {
			a.Press.snap(1.25)
			a.Press.set(1)
		}
		u.badgeLast = n
	}
	if !a.Press.init {
		a.Press.snap(1)
	}
	s := a.Press.value(gtx, springBouncy, u.reduceMotion())
	m := op.Record(gtx.Ops)
	l := u.text(tsSmall, rgb(0xFFFFFF), badgeText(n))
	bd := layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, l.Layout)
	cl := m.Stop()
	textW := bd.Size.X
	bd.Size.X = max(bd.Size.X, bd.Size.Y)
	pos := image.Pt(dims.Size.X-bd.Size.X*3/4, -bd.Size.Y/4)
	off := op.Offset(pos).Push(gtx.Ops)
	mm := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, colBadge, clip.UniformRRect(image.Rectangle{Max: bd.Size}, bd.Size.Y/2).Op(gtx.Ops))
	cx := op.Offset(image.Pt((bd.Size.X-textW)/2, 0)).Push(gtx.Ops)
	cl.Add(gtx.Ops)
	cx.Pop()
	scaledCall(gtx, mm.Stop(), bd.Size, s)
	off.Pop()
	return dims
}

// choiceKeys moves a choice with the arrow keys while one of btns is
// focused; it returns the new index or -1.
func (u *UI) choiceKeys(gtx layout.Context, btns []widget.Clickable, sel int) int {
	picked := -1
	for i := range btns {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &btns[i], Name: key.NameLeftArrow}, key.Filter{Focus: &btns[i], Name: key.NameRightArrow})
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			next := i - 1
			if e.Name == key.NameRightArrow {
				next = i + 1
			}
			if next >= 0 && next < len(btns) {
				picked = next
				u.kbd = true
				u.focusTo(gtx, &btns[next])
			}
		}
	}
	_ = sel
	return picked
}

// Segmented is a single-choice row of segments with a sliding thumb.
type Segmented struct {
	btns     []widget.Clickable
	IconOnly bool // icons without labels (tooltips name them)
	OnVideo  bool // white on translucent white, inside a glass capsule
	tx, tw   spring
}

func (s *Segmented) size(n int) {
	if len(s.btns) != n {
		s.btns = make([]widget.Clickable, n)
	}
}

// segThumb is the selected segment's colour.
func segThumb() color.NRGBA { return pick(curPalette.Dark, rgb(0x5B5B60), rgb(0xFFFFFF)) }

// segmented draws the choices with sel selected; it returns the index the
// user picked (click or arrow keys), or -1.
func (u *UI) segmented(gtx layout.Context, s *Segmented, labels []string, icons []*Icon, sel int) (layout.Dimensions, int) {
	gtx.Constraints.Min = image.Point{} // as wide as its choices
	s.size(len(labels))
	picked := u.choiceKeys(gtx, s.btns, sel)
	for i := range s.btns {
		if s.btns[i].Clicked(gtx) {
			picked = i
		}
	}
	inset := gtx.Dp(2)
	segX := make([]int, len(labels))
	segW := make([]int, len(labels))
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(labels))
		x := 0
		for i := range labels {
			children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				b := &s.btns[i]
				d := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.RadioButton.Add(gtx.Ops)
					semantic.LabelOp(labels[i]).Add(gtx.Ops)
					semantic.SelectedOp(i == sel).Add(gtx.Ops)
					fg := colTextSecondary
					if i == sel || b.Hovered() {
						fg = colText
					}
					if s.OnVideo {
						fg = color.NRGBA{255, 255, 255, 190}
						if i == sel || b.Hovered() {
							fg = rgb(0xFFFFFF)
						}
					}
					gtx.Constraints.Min = image.Pt(gtx.Dp(32), gtx.Dp(28))
					d := layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if i >= len(icons) || icons[i] == nil {
										return layout.Dimensions{}
									}
									d := u.icon(gtx, icons[i], 16, fg, i == sel)
									if !s.IconOnly && labels[i] != "" {
										d.Size.X += gtx.Dp(6)
									}
									return d
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if labels[i] == "" || s.IconOnly && i < len(icons) && icons[i] != nil {
										return layout.Dimensions{}
									}
									return u.text(tsCallout, fg, labels[i]).Layout(gtx)
								}),
							)
						})
					})
					u.focusRing(gtx, b, d.Size, unit.Dp(float32(d.Size.Y)/2/gtx.Metric.PxPerDp))
					return d
				})
				if s.IconOnly {
					u.tooltip(gtx, b, labels[i], TipBelow, d.Size)
				}
				segX[i], segW[i] = x, d.Size.X
				x += d.Size.X
				return d
			})
		}
		return layout.Flex{}.Layout(gtx, children...)
	})
	content := m.Stop()
	h := dims.Size.Y
	track, thumb := colControl, segThumb()
	if s.OnVideo {
		track, thumb = color.NRGBA{255, 255, 255, 26}, color.NRGBA{255, 255, 255, 64}
	}
	paint.FillShape(gtx.Ops, track, clip.UniformRRect(image.Rectangle{Max: dims.Size}, h/2).Op(gtx.Ops))
	if sel >= 0 && sel < len(labels) {
		s.tx.set(float32(segX[sel]))
		s.tw.set(float32(segW[sel]))
		reduce := u.reduceMotion()
		tx, tw := s.tx.value(gtx, springSmooth, reduce), s.tw.value(gtx, springSmooth, reduce)
		th := h - 2*inset
		rect := image.Rect(inset+int(tx+0.5), inset, inset+int(tx+tw+0.5), inset+th)
		if !curPalette.Dark && !s.OnVideo {
			st := op.Offset(rect.Min).Push(gtx.Ops)
			u.shadow(gtx, rect.Size(), unit.Dp(float32(th)/2/gtx.Metric.PxPerDp), u.shadowSm())
			st.Pop()
		}
		paint.FillShape(gtx.Ops, thumb, clip.UniformRRect(rect, th/2).Op(gtx.Ops))
	}
	content.Add(gtx.Ops)
	return dims, picked
}

// switchRow is a title, an optional description and a switch; the whole
// row toggles.
func (u *UI) switchRow(gtx layout.Context, b *widget.Clickable, title, desc string, on, disabled bool) layout.Dimensions {
	if disabled {
		gtx = gtx.Disabled()
	}
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(b.Hovered() && gtx.Enabled(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		semantic.Switch.Add(gtx.Ops)
		semantic.LabelOp(title).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		minH := unit.Dp(48)
		if desc != "" {
			minH = 56
		}
		gtx.Constraints.Min.Y = 0
		tc, dc := colText, colTextSecondary
		if !gtx.Enabled() {
			tc, dc = colTextTertiary, colTextTertiary
		}
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: gap3, Right: gap3, Top: gap2, Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(minH) - 2*gtx.Dp(gap2) // minH with the padding
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, func(gtx layout.Context) layout.Dimensions { return u.switchText(gtx, title, desc, tc, dc) })
				}),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.drawSwitch(gtx, a, on, gtx.Enabled()) }),
			)
		})
		cl := m.Stop()
		if hv > 0 {
			paint.FillShape(gtx.Ops, colorAlpha(colControlHover, uint8(110*hv)), clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(rButton)).Op(gtx.Ops))
		}
		cl.Add(gtx.Ops)
		u.focusRing(gtx, b, dims.Size, rButton)
		return dims
	})
}

// switchText is a switch row's title and description.
func (u *UI) switchText(gtx layout.Context, title, desc string, tc, dc color.NRGBA) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.text(tsBody, tc, title).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if desc == "" {
				return layout.Dimensions{}
			}
			l := u.text(tsCaption, dc, desc)
			l.MaxLines = 2
			return l.Layout(gtx)
		}),
	)
}

// drawSwitch is the switch itself, 38×22 dp: the white knob slides and the
// track takes the accent colour.
func (u *UI) drawSwitch(gtx layout.Context, a *widgetAnim, on, enabled bool) layout.Dimensions {
	w, h := gtx.Dp(38), gtx.Dp(22)
	target := float32(0)
	if on {
		target = 1
	}
	a.Pos.set(target)
	t := min(max(a.Pos.value(gtx, springSnappy, u.reduceMotion()), 0), 1)
	track := lerpColor(colControlPressed, colAccent, t)
	knob := rgb(0xFFFFFF)
	if !enabled {
		track, knob = colControl, colorAlpha(rgb(0xFFFFFF), 140)
	}
	rect := image.Rectangle{Max: image.Pt(w, h)}
	paint.FillShape(gtx.Ops, track, clip.UniformRRect(rect, h/2).Op(gtx.Ops))
	if t < 0.5 {
		edge := colorAlpha(colControlEdge, uint8(255*(1-2*t)))
		paint.FillShape(gtx.Ops, edge, clip.Stroke{Path: clip.UniformRRect(rect, h/2).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())
	}
	in := gtx.Dp(2)
	d := h - 2*in
	x := in + int(t*float32(w-d-2*in)+0.5)
	kr := image.Rectangle{Min: image.Pt(x, in), Max: image.Pt(x+d, in+d)}
	st := op.Offset(kr.Min).Push(gtx.Ops)
	u.shadow(gtx, kr.Size(), unit.Dp(float32(d)/2/gtx.Metric.PxPerDp), u.shadowSm())
	st.Pop()
	paint.FillShape(gtx.Ops, knob, clip.Ellipse(kr).Op(gtx.Ops))
	return layout.Dimensions{Size: rect.Max}
}

// Tabs is a row of tabs.
type Tabs struct{ btns []widget.Clickable }

// tabs draws labelled tabs with sel selected; it returns the picked index or -1.
func (u *UI) tabs(gtx layout.Context, t *Tabs, labels []string, icons []*Icon, sel int) (layout.Dimensions, int) {
	if len(t.btns) != len(labels) {
		t.btns = make([]widget.Clickable, len(labels))
	}
	picked := u.choiceKeys(gtx, t.btns, sel)
	for i := range t.btns {
		if t.btns[i].Clicked(gtx) {
			picked = i
		}
	}
	children := make([]layout.FlexChild, len(labels))
	for i := range labels {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			b := &t.btns[i]
			return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.LabelOp(labels[i]).Add(gtx.Ops)
				semantic.SelectedOp(i == sel).Add(gtx.Ops)
				fg := colTextSecondary
				if i == sel {
					fg = colAccentText
				} else if b.Hovered() {
					fg = colText
				}
				gtx.Constraints.Min.Y = gtx.Dp(44)
				d := layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if i >= len(icons) || icons[i] == nil {
									return layout.Dimensions{}
								}
								return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(16), gtx.Dp(16)))
									return icons[i].Layout(gtx, fg)
								})
							}),
							layout.Rigid(u.text(tsCallout, fg, labels[i]).Layout),
						)
					})
				})
				if i == sel {
					bar := image.Rect(gtx.Dp(8), d.Size.Y-gtx.Dp(2), d.Size.X-gtx.Dp(8), d.Size.Y)
					paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(bar, gtx.Dp(1)).Op(gtx.Ops))
				}
				u.focusRing(gtx, b, d.Size, rControl)
				return d
			})
		})
	}
	return layout.Flex{}.Layout(gtx, children...), picked
}

// slider is a horizontal slider: a 4 dp track (the filled part in the
// accent colour) and an 18 dp white knob; arrow keys step 5 % when it's
// focused. It reports whether the value changed this frame.
func (u *UI) slider(gtx layout.Context, f *widget.Float, label string) (layout.Dimensions, bool) {
	changed := false
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: f}, key.Filter{Focus: f, Name: key.NameLeftArrow}, key.Filter{Focus: f, Name: key.NameRightArrow})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			step := float32(0.05)
			if e.Name == key.NameLeftArrow {
				step = -step
			}
			f.Value = min(max(f.Value+step, 0), 1)
			changed, u.kbd = true, true
		}
	}
	if f.Update(gtx) {
		changed = true
	}
	kr := gtx.Dp(9)
	h := gtx.Dp(32)
	w := max(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
	size := image.Pt(w, h)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(label).Add(gtx.Ops)
	event.Op(gtx.Ops, f)
	// Input: the draggable length is between the knob's extreme centres.
	tr := op.Offset(image.Pt(kr, 0)).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Exact(image.Pt(max(w-2*kr, 1), h))
	f.Layout(g, layout.Horizontal, 9)
	tr.Pop()
	length := float32(max(w-2*kr, 1))
	cx := kr + int(f.Value*length+0.5)
	ty := h/2 - gtx.Dp(2)
	track := image.Rect(kr, ty, w-kr, ty+gtx.Dp(4))
	active, inactive := colAccent, colControlPressed
	if !gtx.Enabled() {
		active = colControlEdge
	}
	paint.FillShape(gtx.Ops, inactive, clip.UniformRRect(track, gtx.Dp(2)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, active, clip.UniformRRect(image.Rect(kr, ty, cx, ty+gtx.Dp(4)), gtx.Dp(2)).Op(gtx.Ops))
	knob := image.Rect(cx-kr, h/2-kr, cx+kr, h/2+kr)
	st := op.Offset(knob.Min).Push(gtx.Ops)
	u.shadow(gtx, knob.Size(), 9, u.shadowSm())
	st.Pop()
	paint.FillShape(gtx.Ops, rgb(0xFFFFFF), clip.Ellipse(knob).Op(gtx.Ops))
	if !curPalette.Dark {
		paint.FillShape(gtx.Ops, colorAlpha(colControlEdge, 120), clip.Stroke{Path: clip.Ellipse(knob).Path(gtx.Ops), Width: 1}.Op())
	}
	u.focusRing(gtx, f, size, rControl)
	return layout.Dimensions{Size: size}, changed
}

// listRow is a clickable row: hover fades a tone in; selected rows get
// the pressed tone.
func (u *UI) listRow(gtx layout.Context, b *widget.Clickable, selected bool, w layout.Widget) layout.Dimensions {
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(b.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		semantic.Button.Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		m := op.Record(gtx.Ops)
		dims := w(gtx)
		cl := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		r := gtx.Dp(rButton)
		switch {
		case selected:
			paint.FillShape(gtx.Ops, colControlPressed, clip.UniformRRect(rect, r).Op(gtx.Ops))
		case hv > 0:
			paint.FillShape(gtx.Ops, colorAlpha(colControlHover, uint8(255*hv)), clip.UniformRRect(rect, r).Op(gtx.Ops))
		}
		cl.Add(gtx.Ops)
		u.focusRing(gtx, b, dims.Size, rButton)
		return dims
	})
}

// sectionHeader titles a group of rows.
func (u *UI) sectionHeader(gtx layout.Context, title string) layout.Dimensions {
	return layout.Inset{Top: gap5, Bottom: gap2, Left: gap1}.Layout(gtx, u.text(tsHeadline, colText, title).Layout)
}

// card is a surface panel with rounded corners around w.
func (u *UI) card(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	cl := m.Stop()
	paint.FillShape(gtx.Ops, colSurface, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(rCard)).Op(gtx.Ops))
	cl.Add(gtx.Ops)
	return dims
}

// emptyState is an icon, a title, a text and an optional action, centred.
func (u *UI) emptyState(gtx layout.Context, ic *Icon, title, msg string, action *widget.Clickable, actionLabel string) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(440))
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ic == nil {
					return layout.Dimensions{}
				}
				return u.icon(gtx, ic, 44, colTextSecondary, false)
			}),
			layout.Rigid(layout.Spacer{Height: gap3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.text(tsTitle, colText, title)
				l.Alignment, l.MaxLines = text.Middle, 2
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if msg == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsBody, colTextSecondary, msg)
					l.Alignment, l.MaxLines = text.Middle, 6
					return l.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if action == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, action, actionLabel, BtnOpts{})
				})
			}),
		)
	})
}
