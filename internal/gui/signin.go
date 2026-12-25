package gui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type signinForm struct {
	email, password  widget.Editor
	remember         bool
	rememberBtn      widget.Clickable
	submit, showPass widget.Clickable
	busy             bool
	err              string
	focused          bool
}

func (s *signinForm) init() {
	s.email.SingleLine, s.email.Submit = true, true
	s.password.SingleLine, s.password.Submit = true, true
	s.password.Mask = '•'
	s.remember = true
}

func (u *UI) submitSignIn() {
	s := &u.signin
	email, pass := strings.TrimSpace(s.email.Text()), s.password.Text()
	if email == "" || pass == "" {
		s.err = "Enter your email and password."
		return
	}
	u.SignIn(email, pass, s.remember)
}

func (u *UI) layoutSignIn(gtx layout.Context) {
	s := &u.signin
	if !s.focused {
		s.focused = true
		var target any = &s.email
		if s.email.Text() != "" {
			target = &s.password // email already filled in
		}
		gtx.Execute(key.FocusCmd{Tag: target})
	}
	for {
		ev, ok := s.email.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			gtx.Execute(key.FocusCmd{Tag: &s.password})
		}
	}
	for {
		ev, ok := s.password.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			u.submitSignIn()
		}
	}
	if s.submit.Clicked(gtx) {
		u.submitSignIn()
	}
	if s.rememberBtn.Clicked(gtx) {
		s.remember = !s.remember
	}
	if s.showPass.Clicked(gtx) {
		if s.password.Mask == 0 {
			s.password.Mask = '•'
		} else {
			s.password.Mask = 0
		}
	}
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(400), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.card(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(gap8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				centred := func(ts TypeStyle, c color.NRGBA, msg string) layout.Widget {
					return func(gtx layout.Context) layout.Dimensions {
						l := u.text(ts, c, msg)
						l.Alignment, l.MaxLines = text.Middle, 3
						return l.Layout(gtx)
					}
				}
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 48) }),
					layout.Rigid(layout.Spacer{Height: gap4}.Layout),
					layout.Rigid(centred(tsTitle, colText, "Tapo Viewer")),
					layout.Rigid(layout.Spacer{Height: gap1}.Layout),
					layout.Rigid(centred(tsBody, colTextMuted, "Sign in with your TP-Link account")),
					layout.Rigid(layout.Spacer{Height: gap6}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.field(gtx, &s.email, "Email", nil) }),
					layout.Rigid(layout.Spacer{Height: gap3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.field(gtx, &s.password, "Password", func(gtx layout.Context) layout.Dimensions {
							ic, tip := icShow, "Show password"
							if s.password.Mask == 0 {
								ic, tip = icHide, "Hide password"
							}
							return u.iconBtn(gtx, &s.showPass, ic, tip, IconOpts{Size: 36, Color: colTextMuted, Side: TipLeft})
						})
					}),
					layout.Rigid(layout.Spacer{Height: gap2}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.checkRow(gtx, &s.rememberBtn, "Stay signed in", s.remember)
						})
					}),
					layout.Rigid(layout.Spacer{Height: gap4}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						label := "Sign in"
						if s.busy {
							label = "Signing in…"
						}
						return u.button(gtx, &s.submit, label, BtnOpts{Busy: s.busy, Wide: true})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.err == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
									return icWarning.Layout(gtx, colError)
								}),
								layout.Rigid(layout.Spacer{Width: gap2}.Layout),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									l := u.text(tsBody, colError, s.err)
									l.MaxLines, l.Alignment = 4, text.Start
									return l.Layout(gtx)
								}),
							)
						})
					}),
				)
			})
		})
	})
}

// field is an outlined single-line editor with an optional trailing widget.
func (u *UI) field(gtx layout.Context, ed *widget.Editor, hint string, trailing layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	border, width := colOutlineStrong, gtx.Dp(1)
	if gtx.Focused(ed) {
		border, width = colAccent, gtx.Dp(2)
		u.typingNext = true
	}
	m := op.Record(gtx.Ops)
	d := layout.Inset{Left: gap3, Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(48)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
					e := material.Editor(u.th, ed, hint)
					e.Color, e.HintColor, e.SelectionColor = colText, colTextMuted, colorAlpha(colAccent, 0x60)
					e.TextSize = tsSubtitle.Size
					return e.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if trailing == nil {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(gap2), 0)}
				}
				return trailing(gtx)
			}),
		)
	})
	c := m.Stop()
	rect := image.Rectangle{Max: d.Size}
	r := gtx.Dp(rButton)
	paint.FillShape(gtx.Ops, colSurface3, clip.UniformRRect(rect, r).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, border, clip.Stroke{Path: clip.UniformRRect(rect, r).Path(gtx.Ops), Width: float32(width)}.Op())
	c.Add(gtx.Ops)
	return d
}

// checkRow is a check box with a label; the whole row is clickable.
func (u *UI) checkRow(gtx layout.Context, b *widget.Clickable, label string, on bool) layout.Dimensions {
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.CheckBox.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		gtx.Constraints.Min = image.Pt(0, gtx.Dp(32))
		d := layout.Inset{Top: 6, Bottom: 6, Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz, r := gtx.Dp(20), gtx.Dp(5)
					if on {
						paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rect(0, 0, sz, sz), r).Op(gtx.Ops))
						off := op.Offset(image.Pt(gtx.Dp(2), gtx.Dp(2))).Push(gtx.Ops)
						c := gtx
						c.Constraints = layout.Exact(image.Pt(sz-gtx.Dp(4), sz-gtx.Dp(4)))
						icCheck.Layout(c, colOnAccent)
						off.Pop()
					} else {
						paint.FillShape(gtx.Ops, colOutlineStrong, clip.Stroke{Path: clip.UniformRRect(image.Rect(1, 1, sz-1, sz-1), r).Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
					}
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Rigid(u.text(tsBody, colText, label).Layout),
			)
		})
		u.focusRing(gtx, b, d.Size, rControl)
		return d
	})
}
