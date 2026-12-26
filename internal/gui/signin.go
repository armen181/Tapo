package gui

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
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
		u.focusTo(gtx, target)
	}
	for {
		ev, ok := s.email.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			u.focusTo(gtx, &s.password)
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
					layout.Rigid(centred(tsBody, colTextSecondary, "Sign in with your TP-Link account")),
					layout.Rigid(layout.Spacer{Height: gap6}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.field(gtx, &s.email, "Email", nil) }),
					layout.Rigid(layout.Spacer{Height: gap3}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.field(gtx, &s.password, "Password", func(gtx layout.Context) layout.Dimensions {
							ic, tip := icShow, "Show password"
							if s.password.Mask == 0 {
								ic, tip = icHide, "Hide password"
							}
							return u.iconBtn(gtx, &s.showPass, ic, tip, IconOpts{Size: 36, Color: colTextSecondary, Side: TipLeft})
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

// field is a large text field with an optional trailing widget.
func (u *UI) field(gtx layout.Context, ed *widget.Editor, hint string, trailing layout.Widget) layout.Dimensions {
	return u.textField(gtx, ed, hint, FieldOpts{Large: true, Trailing: trailing})
}

// checkRow is a check box with a label.
func (u *UI) checkRow(gtx layout.Context, b *widget.Clickable, label string, on bool) layout.Dimensions {
	return u.checkbox(gtx, b, label, on)
}
