package gui

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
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
	lastErr          string // the error the card last shook for
	shake            fade   // the shake's clock (on: shaking)
	shakeX           int    // the card's offset last frame (tests)
	looped           bool   // the background animated last frame (tests)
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
	u.ambient(gtx)
	// A new error shakes the card: three short swings, fading.
	if s.err != s.lastErr {
		if s.err != "" {
			s.shake = fade{}
			s.shake.set(true, gtx.Now)
		}
		s.lastErr = s.err
	}
	s.shakeX = 0
	if s.shake.on && !s.shake.at.IsZero() && !u.reduceMotion() {
		const dur = 300 * time.Millisecond
		if t := gtx.Now.Sub(s.shake.at); t < dur {
			p := float64(t) / float64(dur)
			s.shakeX = int(float64(gtx.Dp(10)) * math.Sin(p*3.5*2*math.Pi) * (1 - p))
			gtx.Execute(op.InvalidateCmd{})
		} else {
			s.shake = fade{}
		}
	}
	so := op.Offset(image.Pt(s.shakeX, 0)).Push(gtx.Ops)
	defer so.Pop()
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(380), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
		return u.signinCard(gtx, func(gtx layout.Context) layout.Dimensions {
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
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 64) }),
					layout.Rigid(layout.Spacer{Height: gap4}.Layout),
					layout.Rigid(centred(TypeStyle{24, 30, tsLargeTitle.Weight}, colText, "Welcome to Tapo Viewer")),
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
							return u.iconBtn(gtx, &s.showPass, ic, tip, IconOpts{Size: 32, Color: colTextSecondary, Side: TipLeft})
						})
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						// The error's slot is always there (two lines), so the
						// card doesn't move when one appears.
						h := gtx.Dp(6) + 2*gtx.Sp(tsCallout.Line)
						gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h))
						if s.err != "" {
							layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(16), gtx.Dp(16)))
										return icWarning.Layout(gtx, colError)
									}),
									layout.Rigid(layout.Spacer{Width: 6}.Layout),
									layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
										l := u.text(tsCallout, colError, s.err)
										l.MaxLines, l.Alignment = 2, text.Start
										return l.Layout(gtx)
									}),
								)
							})
						}
						return layout.Dimensions{Size: gtx.Constraints.Max}
					}),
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
						return u.button(gtx, &s.submit, label, BtnOpts{Busy: s.busy, Wide: true, Large: true})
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

// signinCard is the sign-in form's glass card.
func (u *UI) signinCard(gtx layout.Context, w layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	d := w(gtx)
	c := m.Stop()
	u.shadow(gtx, d.Size, rPanel, u.shadowLg())
	u.glass(gtx, d.Size, rPanel, colElevated)
	c.Add(gtx.Ops)
	return d
}

// ambient is the sign-in screen's background: two soft accent-tinted
// gradients drifting on a 20 s loop (still with Reduce motion).
func (u *UI) ambient(gtx layout.Context) {
	size := gtx.Constraints.Max
	paint.Fill(gtx.Ops, colBg)
	t := 0.0
	if !u.reduceMotion() {
		t = float64(gtx.Now.UnixMilli()%20000) / 20000 * 2 * math.Pi
		u.loop(gtx)
		u.signin.looped = true
	}
	tint := colorAlpha(colAccent, pick[uint8](curPalette.Dark, 70, 50))
	clear := colorAlpha(colAccent, 0)
	w, h := float32(size.X), float32(size.Y)
	a := f32.Pt(w*(0.15+0.1*float32(math.Cos(t))), h*(0.1+0.08*float32(math.Sin(t))))
	b := f32.Pt(w*(0.55+0.1*float32(math.Sin(t))), h*(0.75+0.08*float32(math.Cos(t))))
	st := clip.Rect{Max: size}.Push(gtx.Ops)
	paint.LinearGradientOp{Stop1: a, Color1: tint, Stop2: b, Color2: clear}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	c := f32.Pt(w*(0.9-0.08*float32(math.Sin(t))), h*(0.95-0.06*float32(math.Cos(t))))
	d := f32.Pt(w*(0.5+0.08*float32(math.Cos(t))), h*(0.3+0.06*float32(math.Sin(t))))
	paint.LinearGradientOp{Stop1: c, Color1: colorAlpha(accents[1].Base, pick[uint8](curPalette.Dark, 45, 30)), Stop2: d, Color2: colorAlpha(accents[1].Base, 0)}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	st.Pop()
	_ = clear
}
