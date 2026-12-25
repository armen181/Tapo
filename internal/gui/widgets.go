package gui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// fill paints the whole available area.
func fill(gtx layout.Context, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: gtx.Constraints.Max}.Op())
}

// rrect paints a rounded rectangle of the given size.
func rrect(gtx layout.Context, c color.NRGBA, r unit.Dp, size image.Point) {
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(r)).Op(gtx.Ops))
}

// panel draws w on a rounded background.
func panel(gtx layout.Context, bg color.NRGBA, r unit.Dp, w layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		rrect(gtx, bg, r, gtx.Constraints.Min)
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, w)
}

func (u *UI) label(size unit.Sp, c color.NRGBA, s string) material.LabelStyle {
	l := material.Label(u.th, size, s)
	l.Color = c
	l.MaxLines = 1
	l.Truncator = "…"
	return l
}

func (u *UI) wrapLabel(size unit.Sp, c color.NRGBA, s string, align text.Alignment) material.LabelStyle {
	l := material.Label(u.th, size, s)
	l.Color, l.Alignment = c, align
	return l
}

// iconButton is a round, borderless icon button with a hover highlight.
func iconButton(gtx layout.Context, btn *widget.Clickable, ic *widget.Icon, fg color.NRGBA, size unit.Dp) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(size + 16)
		if btn.Hovered() {
			paint.FillShape(gtx.Ops, colSurfaceHover, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
		}
		off := op.Offset(image.Pt(gtx.Dp(8), gtx.Dp(8))).Push(gtx.Ops)
		gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(size), gtx.Dp(size)))
		ic.Layout(gtx, fg)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(d, d)}
	})
}

// appMark is the accent circle with a camera icon.
func appMark(gtx layout.Context, size unit.Dp) layout.Dimensions {
	d := gtx.Dp(size)
	paint.FillShape(gtx.Ops, colAccent, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
	in := d * 22 / 100
	off := op.Offset(image.Pt(in, in)).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(d-2*in, d-2*in))
	icCamera.Layout(gtx, colOnAccent)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(d, d)}
}

// topBar holds the shell's top bar widgets.
type topBar struct {
	cams, grid, events, account, signOut, scrim widget.Clickable
	menuOpen                                    bool
}

func (u *UI) layoutTopBar(gtx layout.Context) layout.Dimensions {
	if u.screen == ScreenCamera {
		return u.layoutCameraBar(gtx)
	}
	if u.screen == ScreenEvent {
		return u.layoutEventBar(gtx)
	}
	if u.bar.events.Clicked(gtx) {
		u.ShowEvents()
	}
	if u.bar.cams.Clicked(gtx) {
		u.ShowCameras()
	}
	if u.bar.grid.Clicked(gtx) {
		u.ShowGrid()
	}
	if u.bar.account.Clicked(gtx) {
		u.bar.menuOpen = !u.bar.menuOpen
	}
	compact := sizeClass(widthDp(gtx)) == Compact
	return u.bar.frame(gtx, func(gtx layout.Context) layout.Dimensions {
		title := "Tapo Viewer"
		if compact {
			title = "Tapo"
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 32) }),
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(unit.Sp(18), colText, title)
				l.Font.Weight = font.Medium
				return l.Layout(gtx)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segment(gtx, &u.bar.cams, icList, "Cameras", u.screen == ScreenCameras, compact)
			}),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.segment(gtx, &u.bar.grid, icGrid, "Grid", u.screen == ScreenGrid, compact)
			}),
			layout.Rigid(layout.Spacer{Width: 4}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.withBadge(gtx, u.newEvents, func(gtx layout.Context) layout.Dimensions {
					return u.segment(gtx, &u.bar.events, icBell, "Events", u.screen == ScreenEvents, compact)
				})
			}),
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return iconButton(gtx, &u.bar.account, icAccount, colTextDim, 24)
			}),
		)
	})
}

// frame draws the 56 dp bar background with its bottom border.
func (b *topBar) frame(gtx layout.Context, w layout.Widget) layout.Dimensions {
	h := gtx.Dp(56)
	size := image.Pt(gtx.Constraints.Max.X, h)
	paint.FillShape(gtx.Ops, colSurface, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colBorder, clip.Rect{Min: image.Pt(0, h-1), Max: size}.Op())
	gtx.Constraints = layout.Exact(size)
	layout.Inset{Left: 16, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		// Center clears both minimums (W only clears the width), so items
		// keep their natural height and are centred vertically; the row's
		// flexible spacer still stretches it to the full width.
		return layout.Center.Layout(gtx, w)
	})
	return layout.Dimensions{Size: size}
}

// segment is one pill of the Cameras/Grid toggle.
func (u *UI) segment(gtx layout.Context, btn *widget.Clickable, ic *widget.Icon, label string, selected, compact bool) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		bg, fg := color.NRGBA{}, colTextDim
		switch {
		case selected:
			bg, fg = colAccent, colOnAccent
		case btn.Hovered():
			bg, fg = colSurfaceHover, colText
		}
		return panel(gtx, bg, 18, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 7, Bottom: 7, Left: 12, Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
						return ic.Layout(gtx, fg)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if compact {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, u.label(unit.Sp(14), fg, label).Layout)
					}),
				)
			})
		})
	})
}

func (u *UI) layoutAccountMenu(gtx layout.Context) {
	if !u.bar.menuOpen {
		return
	}
	if u.bar.scrim.Clicked(gtx) {
		u.bar.menuOpen = false
		return
	}
	if u.bar.signOut.Clicked(gtx) {
		u.SignOut()
		return
	}
	u.bar.scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
	w := gtx.Dp(240)
	off := op.Offset(image.Pt(gtx.Constraints.Max.X-w-gtx.Dp(12), gtx.Dp(60))).Push(gtx.Ops)
	defer off.Pop()
	gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Dp(300))}
	panel(gtx, colSurfaceHover, 12, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx,
						u.label(unit.Sp(13), colTextDim, "Signed in as "+u.d.Account.Status().Email).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.bar.signOut.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							if u.bar.signOut.Hovered() {
								rrect(gtx, colBorder, 8, gtx.Constraints.Min)
							}
							return layout.Dimensions{Size: gtx.Constraints.Min}
						}, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx layout.Context) layout.Dimensions {
										gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(20), gtx.Dp(20)))
										return icLogout.Layout(gtx, colText)
									}),
									layout.Rigid(layout.Spacer{Width: 12}.Layout),
									layout.Rigid(u.label(unit.Sp(15), colText, "Sign out").Layout),
								)
							})
						})
					})
				}),
			)
		})
	})
}

// layoutAt lays w out with its origin at pt.
func layoutAt(gtx layout.Context, pt image.Point, w layout.Widget) layout.Dimensions {
	defer op.Offset(pt).Push(gtx.Ops).Pop()
	return w(gtx)
}

// withBadge draws w with a small count in its top-right corner (n > 0).
func (u *UI) withBadge(gtx layout.Context, n int, w layout.Widget) layout.Dimensions {
	dims := w(gtx)
	if n <= 0 {
		return dims
	}
	label := itoa(n)
	if n > 99 {
		label = "99+"
	}
	m := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	bd := panel(gtx, rgb(0xE5484D), 9, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, u.label(unit.Sp(11), colText, label).Layout)
	})
	call := m.Stop()
	defer op.Offset(image.Pt(dims.Size.X-bd.Size.X+gtx.Dp(4), -gtx.Dp(4))).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return dims
}
