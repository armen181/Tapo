package gui

import (
	"image"
	"image/color"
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
	"gioui.org/widget/material"
)

// chip is a selectable pill (filters, saved positions).
func (u *UI) chip(gtx layout.Context, b *widget.Clickable, label string, selected bool) layout.Dimensions {
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		bg, fg, border := colControl, colText, colSeparator
		if selected {
			bg, fg, border = colorAlpha(colAccent, 0x38), colText, colAccent
		} else if b.Hovered() {
			bg = colControlPressed
		}
		gtx.Constraints.Min = image.Pt(gtx.Dp(32), gtx.Dp(32))
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !selected {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(16), gtx.Dp(16)))
							return icCheck.Layout(gtx, colAccentText)
						})
					}),
					layout.Rigid(u.text(tsLabel, fg, label).Layout),
				)
			})
		})
		c := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		r := dims.Size.Y / 2
		paint.FillShape(gtx.Ops, bg, clip.UniformRRect(rect, r).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, border, clip.Stroke{Path: clip.UniformRRect(rect, r).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		c.Add(gtx.Ops)
		u.focusRing(gtx, b, dims.Size, unit.Dp(float32(r)/gtx.Metric.PxPerDp))
		return dims
	})
}

// Status is a state shown as icon + text + colour (never colour alone).
type Status struct {
	Label string
	Icon  *widget.Icon
	Color color.NRGBA
}

// statusChip shows a status on a dark pill (readable over video too).
func (u *UI) statusChip(gtx layout.Context, s Status) layout.Dimensions {
	if s.Icon == nil && testing.Testing() {
		panic("status without an icon: " + s.Label)
	}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: gap2, Right: 10, Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if s.Icon == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(12), gtx.Dp(12)))
					return s.Icon.Layout(gtx, s.Color)
				})
			}),
			layout.Rigid(u.text(tsCaption, colText, s.Label).Layout),
		)
	})
	c := m.Stop()
	r := dims.Size.Y / 2
	paint.FillShape(gtx.Ops, color.NRGBA{A: 0xB3}, clip.UniformRRect(image.Rectangle{Max: dims.Size}, r).Op(gtx.Ops))
	c.Add(gtx.Ops)
	return dims
}

// badgeText is a count for a badge: "1" … "99", then "99+".
func badgeText(n int) string {
	if n > 99 {
		return "99+"
	}
	return strconv.Itoa(n)
}

// badge draws w with a count at its top right (nothing when n is 0).
func (u *UI) badge(gtx layout.Context, n int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if n <= 0 {
		return dims
	}
	m := op.Record(gtx.Ops)
	l := u.text(TypeStyle{11, 14, tsLabel.Weight}, colOnAccent, badgeText(n))
	bd := layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, l.Layout)
	c := m.Stop()
	textW := bd.Size.X
	bd.Size.X = max(bd.Size.X, bd.Size.Y)
	at := image.Pt(dims.Size.X-bd.Size.X*3/4, -bd.Size.Y/4)
	off := op.Offset(at).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rectangle{Max: bd.Size}, bd.Size.Y/2).Op(gtx.Ops))
	cx := op.Offset(image.Pt((bd.Size.X-textW)/2, 0)).Push(gtx.Ops)
	c.Add(gtx.Ops)
	cx.Pop()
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

// Segmented is a single-choice row of segments.
type Segmented struct{ btns []widget.Clickable }

func (s *Segmented) size(n int) {
	if len(s.btns) != n {
		s.btns = make([]widget.Clickable, n)
	}
}

// segmented draws the choices with sel selected; it returns the index the
// user picked (click or arrow keys), or -1.
func (u *UI) segmented(gtx layout.Context, s *Segmented, labels []string, icons []*widget.Icon, sel int) (layout.Dimensions, int) {
	gtx.Constraints.Min = image.Point{} // as wide as its choices
	s.size(len(labels))
	picked := u.choiceKeys(gtx, s.btns, sel)
	for i := range s.btns {
		if s.btns[i].Clicked(gtx) {
			picked = i
		}
	}
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(labels))
		for i := range labels {
			children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				b := &s.btns[i]
				return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.RadioButton.Add(gtx.Ops)
					semantic.LabelOp(labels[i]).Add(gtx.Ops)
					semantic.SelectedOp(i == sel).Add(gtx.Ops)
					fg := colTextSecondary
					var bg color.NRGBA
					switch {
					case i == sel:
						bg, fg = colAccent, colOnAccent
					case b.Hovered():
						bg, fg = colControlPressed, colText
					}
					gtx.Constraints.Min = image.Pt(gtx.Dp(36), gtx.Dp(30))
					cm := op.Record(gtx.Ops)
					d := layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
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
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if labels[i] == "" {
										return layout.Dimensions{}
									}
									return u.text(tsLabel, fg, labels[i]).Layout(gtx)
								}),
							)
						})
					})
					c := cm.Stop()
					if bg.A != 0 {
						paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(rControl)).Op(gtx.Ops))
					}
					c.Add(gtx.Ops)
					u.focusRing(gtx, b, d.Size, rControl)
					return d
				})
			})
		}
		return layout.Flex{}.Layout(gtx, children...)
	})
	c := m.Stop()
	paint.FillShape(gtx.Ops, colControl, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(rButton)-2).Op(gtx.Ops))
	c.Add(gtx.Ops)
	return dims, picked
}

// switchRow is a title, an optional description and a switch; the whole
// row toggles.
func (u *UI) switchRow(gtx layout.Context, b *widget.Clickable, title, desc string, on, disabled bool) layout.Dimensions {
	if disabled {
		gtx = gtx.Disabled()
	}
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Switch.Add(gtx.Ops)
		semantic.LabelOp(title).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		minH := unit.Dp(48)
		if desc != "" {
			minH = 56
		}
		gtx.Constraints.Min.Y = gtx.Dp(minH)
		tc, dc := colText, colTextSecondary
		if !gtx.Enabled() {
			tc, dc = colTextTertiary, colTextTertiary
		}
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: gap4, Right: gap4, Top: gap2, Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, func(gtx layout.Context) layout.Dimensions { return u.switchText(gtx, title, desc, tc, dc) })
				}),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.drawSwitch(gtx, on, gtx.Enabled()) }),
			)
		})
		c := m.Stop()
		if b.Hovered() && gtx.Enabled() {
			paint.FillShape(gtx.Ops, colorAlpha(colControl, 0xA0), clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(rButton)).Op(gtx.Ops))
		}
		c.Add(gtx.Ops)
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

// drawSwitch is the switch itself: 40×22 dp.
func (u *UI) drawSwitch(gtx layout.Context, on, enabled bool) layout.Dimensions {
	w, h := gtx.Dp(40), gtx.Dp(22)
	track, knob, border := colControlPressed, colTextSecondary, colControlEdge
	if on {
		track, knob, border = colAccent, colOnAccent, colAccent
	}
	if !enabled {
		track, knob, border = colControl, colTextTertiary, colSeparator
	}
	rect := image.Rectangle{Max: image.Pt(w, h)}
	paint.FillShape(gtx.Ops, track, clip.UniformRRect(rect, h/2).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, border, clip.Stroke{Path: clip.UniformRRect(rect, h/2).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	d := h - gtx.Dp(6)
	x := gtx.Dp(3)
	if on {
		x = w - d - gtx.Dp(3)
	}
	kr := image.Rectangle{Min: image.Pt(x, gtx.Dp(3)), Max: image.Pt(x+d, gtx.Dp(3)+d)}
	paint.FillShape(gtx.Ops, knob, clip.Ellipse(kr).Op(gtx.Ops))
	return layout.Dimensions{Size: rect.Max}
}

// Tabs is a row of tabs.
type Tabs struct{ btns []widget.Clickable }

// tabs draws labelled tabs with sel selected; it returns the picked index or -1.
func (u *UI) tabs(gtx layout.Context, t *Tabs, labels []string, icons []*widget.Icon, sel int) (layout.Dimensions, int) {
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
							layout.Rigid(u.text(tsLabel, fg, labels[i]).Layout),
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

// slider is a horizontal slider; arrow keys step 5 % when it's focused. It
// reports whether the value changed this frame.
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
	gtx.Constraints.Min.Y = gtx.Dp(32)
	s := material.Slider(u.th, f)
	s.Color = colAccent
	m := op.Record(gtx.Ops)
	dims := s.Layout(gtx)
	c := m.Stop()
	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	semantic.LabelOp(label).Add(gtx.Ops)
	event.Op(gtx.Ops, f)
	c.Add(gtx.Ops)
	u.focusRing(gtx, f, dims.Size, rControl)
	return dims, changed
}

// listRow is a clickable row (hover tone; selected with an accent bar).
func (u *UI) listRow(gtx layout.Context, b *widget.Clickable, selected bool, w layout.Widget) layout.Dimensions {
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		m := op.Record(gtx.Ops)
		dims := w(gtx)
		c := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		r := gtx.Dp(rButton)
		switch {
		case selected:
			paint.FillShape(gtx.Ops, colControlPressed, clip.UniformRRect(rect, r).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rect(0, gtx.Dp(10), gtx.Dp(3), dims.Size.Y-gtx.Dp(10)), gtx.Dp(2)).Op(gtx.Ops))
		case b.Hovered():
			paint.FillShape(gtx.Ops, colControl, clip.UniformRRect(rect, r).Op(gtx.Ops))
		}
		c.Add(gtx.Ops)
		u.focusRing(gtx, b, dims.Size, rButton)
		return dims
	})
}

// sectionHeader titles a group of rows.
func (u *UI) sectionHeader(gtx layout.Context, title string) layout.Dimensions {
	return layout.Inset{Top: gap6, Bottom: gap2}.Layout(gtx, u.text(tsSubtitle, colText, title).Layout)
}

// card is a surface2 panel with rounded corners around w.
func (u *UI) card(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	dims := w(gtx)
	c := m.Stop()
	paint.FillShape(gtx.Ops, colSurface, clip.UniformRRect(image.Rectangle{Max: dims.Size}, gtx.Dp(rCard)).Op(gtx.Ops))
	c.Add(gtx.Ops)
	return dims
}

// emptyState is an icon, a title, a text and an optional action, centred.
func (u *UI) emptyState(gtx layout.Context, ic *widget.Icon, title, msg string, action *widget.Clickable, actionLabel string) layout.Dimensions {
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(440))
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if ic == nil {
					return layout.Dimensions{}
				}
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(48), gtx.Dp(48)))
				return ic.Layout(gtx, colTextSecondary)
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

// spinner is the accent progress ring.
func (u *UI) spinner(gtx layout.Context, size unit.Dp) layout.Dimensions {
	return u.spinnerColor(gtx, size, colAccent)
}
