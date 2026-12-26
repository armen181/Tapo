package gui

import (
	"image"

	"gioui.org/f32"
	"gioui.org/unit"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
)

// Toolbar is a screen's top bar (spec "Stage 7b: Shell"): the sidebar
// button when the sidebar is hidden, Back on detail screens, the title and
// subtitle, and trailing controls.
type Toolbar struct {
	Title, Subtitle string
	Back            *widget.Clickable
	Trailing        layout.Widget
	NoSidebarBtn    bool // a pane beside another toolbar that already has it
}

const toolbarH = 52

// toolbar lays a toolbar out across the width.
func (u *UI) toolbar(gtx layout.Context, t Toolbar) layout.Dimensions {
	h := max(gtx.Dp(toolbarH), gtx.Sp(tsTitle.Line)+gtx.Sp(tsCaption.Line)+gtx.Dp(12))
	top := gtx.Dp(sidebarInset) // level with the floating sidebar's top
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, h+top))
	pad := gtx.Dp(gap4)
	if !u.sidebarDocked() {
		pad = gtx.Dp(gap3)
	}
	return layout.Inset{Top: unitPx(gtx, top), Left: unitPx(gtx, pad), Right: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.NoSidebarBtn {
					return layout.Dimensions{}
				}
				tip := "Show the sidebar"
				if u.sidebarDocked() {
					tip = "Hide the sidebar"
				}
				return layout.Inset{Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.iconBtn(gtx, &u.side.toggle, icSidebar, tip, IconOpts{})
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.Back == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.iconBtn(gtx, t.Back, icBack, "Back", IconOpts{})
				})
			}),
			layout.Rigid(layout.Spacer{Width: gap1}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.text(tsTitle, colText, t.Title).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if t.Subtitle == "" {
								return layout.Dimensions{}
							}
							return u.text(tsCaption, colTextSecondary, t.Subtitle).Layout(gtx)
						}),
					)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if t.Trailing == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: gap3}.Layout(gtx, t.Trailing)
			}),
		)
	})
}

// scrollEdge draws a soft fade at the top of scrolled content, under the
// toolbar (y is where the content starts).
func (u *UI) scrollEdge(gtx layout.Context, y int, scrolled bool) {
	if !scrolled {
		return
	}
	h := gtx.Dp(14)
	st := clip.Rect(image.Rect(0, y, gtx.Constraints.Max.X, y+h)).Push(gtx.Ops)
	defer st.Pop()
	c1 := colBg
	c2 := colBg
	c2.A = 0
	paint.LinearGradientOp{Stop1: pt32(0, y), Color1: c1, Stop2: pt32(0, y+h), Color2: c2}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	_ = op.Ops{}
}

func pt32(x, y int) f32.Point { return f32.Pt(float32(x), float32(y)) }

// unitPx converts pixels back to dp for an inset.
func unitPx(gtx layout.Context, px int) unit.Dp { return unit.Dp(float32(px) / gtx.Metric.PxPerDp) }
