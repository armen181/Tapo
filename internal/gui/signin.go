package gui

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type signinForm struct {
	email, password  widget.Editor
	remember         widget.Bool
	submit, showPass widget.Clickable
	busy             bool
	err              string
	focused          bool
}

func (s *signinForm) init() {
	s.email.SingleLine, s.email.Submit = true, true
	s.password.SingleLine, s.password.Submit = true, true
	s.password.Mask = '•'
	s.remember.Value = true
}

func (u *UI) submitSignIn() {
	s := &u.signin
	email, pass := strings.TrimSpace(s.email.Text()), s.password.Text()
	if email == "" || pass == "" {
		s.err = "Enter your email and password."
		return
	}
	u.SignIn(email, pass, s.remember.Value)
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
		return panel(gtx, colSurface, 16, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(32).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 64) }),
					layout.Rigid(layout.Spacer{Height: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.wrapLabel(unit.Sp(24), colText, "Tapo Viewer", text.Middle)
						l.Font.Weight = font.Bold
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 6}.Layout),
					layout.Rigid(u.wrapLabel(unit.Sp(14), colTextDim, "Sign in with your TP-Link account", text.Middle).Layout),
					layout.Rigid(layout.Spacer{Height: 28}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.field(gtx, &s.email, "Email", nil)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.field(gtx, &s.password, "Password", func(gtx layout.Context) layout.Dimensions {
							ic := icShow
							if s.password.Mask == 0 {
								ic = icHide
							}
							return iconButton(gtx, &s.showPass, ic, colTextDim, 20)
						})
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.checkbox(gtx, &s.remember, "Stay signed in")
						})
					}),
					layout.Rigid(layout.Spacer{Height: 20}.Layout),
					layout.Rigid(u.layoutSubmit),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.err == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: 14}.Layout(gtx, u.wrapLabel(unit.Sp(14), colError, s.err, text.Middle).Layout)
					}),
				)
			})
		})
	})
}

// field is an outlined single-line editor with an optional trailing widget.
func (u *UI) field(gtx layout.Context, ed *widget.Editor, hint string, trailing layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	border := colBorder
	if gtx.Focused(ed) {
		border = colAccent
		u.typingNext = true
	}
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		sz := gtx.Constraints.Min
		rrect(gtx, border, 10, sz)
		inner := gtx
		inner.Constraints = layout.Exact(sz.Sub(image.Pt(2*gtx.Dp(1), 2*gtx.Dp(1))))
		layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			rrect(gtx, colBg, 9, sz.Sub(image.Pt(2*gtx.Dp(1), 2*gtx.Dp(1))))
			return layout.Dimensions{Size: sz}
		})
		return layout.Dimensions{Size: sz}
	}, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 14, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(48)
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.Y = 0 // let the row centre the text vertically
					e := material.Editor(u.th, ed, hint)
					e.Color, e.HintColor, e.SelectionColor = colText, colTextDim, colAccent
					e.SelectionColor.A = 0x60
					e.TextSize = unit.Sp(15)
					return e.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if trailing == nil {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(8), 0)}
					}
					return trailing(gtx)
				}),
			)
		})
	})
}

func (u *UI) layoutSubmit(gtx layout.Context) layout.Dimensions {
	s := &u.signin
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if s.busy {
		gtx = gtx.Disabled()
	}
	return s.submit.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg := colAccent
		if s.submit.Hovered() && !s.busy {
			bg = rgb(0x1FCFC0)
		}
		return panel(gtx, bg, 10, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = gtx.Dp(48)
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if !s.busy {
					l := u.label(unit.Sp(16), colOnAccent, "Sign in")
					l.Font.Weight = font.Medium
					return l.Layout(gtx)
				}
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
						l := material.Loader(u.th)
						l.Color = colOnAccent
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Width: 10}.Layout),
					layout.Rigid(u.label(unit.Sp(16), colOnAccent, "Signing in…").Layout),
				)
			})
		})
	})
}

// checkbox is an accent check box with a label; the whole row is clickable.
func (u *UI) checkbox(gtx layout.Context, b *widget.Bool, label string) layout.Dimensions {
	b.Update(gtx)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(20)
					r := gtx.Dp(5)
					if b.Value {
						paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rect(0, 0, sz, sz), r).Op(gtx.Ops))
						off := op.Offset(image.Pt(gtx.Dp(2), gtx.Dp(2))).Push(gtx.Ops)
						c := gtx
						c.Constraints = layout.Exact(image.Pt(sz-gtx.Dp(4), sz-gtx.Dp(4)))
						icCheck.Layout(c, colOnAccent)
						off.Pop()
					} else {
						paint.FillShape(gtx.Ops, colTextDim, clip.Stroke{Path: clip.UniformRRect(image.Rect(1, 1, sz-1, sz-1), r).Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
					}
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(u.label(unit.Sp(14), colText, label).Layout),
			)
		})
	})
}
