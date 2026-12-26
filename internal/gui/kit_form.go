package gui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// checkbox is a 16 dp box with a label, both centred on the row; the whole
// row is clickable and the tick draws itself in.
func (u *UI) checkbox(gtx layout.Context, b *widget.Clickable, label string, on bool) layout.Dimensions {
	a := u.anim(b)
	target := float32(0)
	if on {
		target = 1
	}
	if !a.Pos.init {
		a.Pos.snap(target)
	}
	a.Pos.set(target)
	t := min(max(a.Pos.value(gtx, springSnappy, u.reduceMotion()), 0), 1)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.CheckBox.Add(gtx.Ops)
		semantic.LabelOp(label).Add(gtx.Ops)
		semantic.SelectedOp(on).Add(gtx.Ops)
		gtx.Constraints.Min = image.Point{}
		box, gap := gtx.Dp(16), gtx.Dp(8)
		m := op.Record(gtx.Ops)
		ld := u.text(tsBody, colText, label).Layout(gtx.Disabled())
		lc := m.Stop()
		h := max(gtx.Dp(32), ld.Size.Y)
		w := box + gap + ld.Size.X + gtx.Dp(4)
		by := (h - box) / 2
		r := gtx.Dp(4)
		rect := image.Rect(0, by, box, by+box)
		if t > 0 {
			paint.FillShape(gtx.Ops, colorAlpha(colAccent, uint8(255*t)), clip.UniformRRect(rect, r).Op(gtx.Ops))
		}
		if t < 1 {
			fill := pick(curPalette.Dark, colControl, rgb(0xFFFFFF))
			paint.FillShape(gtx.Ops, colorAlpha(fill, uint8(255*(1-t))), clip.UniformRRect(rect.Inset(1), r).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, colorAlpha(colControlEdge, uint8(255*(1-t))), clip.Stroke{Path: clip.UniformRRect(rect, r).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())
		}
		if t > 0 {
			// The tick, drawn up to t of its length.
			s := float32(box) / 24
			var p clip.Path
			p.Begin(gtx.Ops)
			for i, q := range tickPolyline(t) {
				q = q.Mul(s).Add(f32.Pt(0, float32(by)))
				if i == 0 {
					p.MoveTo(q)
				} else {
					p.LineTo(q)
				}
			}
			paint.FillShape(gtx.Ops, colOnAccent, clip.Stroke{Path: p.End(), Width: max(1.5, 2.2*s)}.Op())
		}
		off := op.Offset(image.Pt(box+gap, (h-ld.Size.Y)/2)).Push(gtx.Ops)
		lc.Add(gtx.Ops)
		off.Pop()
		u.focusRing(gtx, b, image.Pt(w, h), rControl)
		return layout.Dimensions{Size: image.Pt(w, h)}
	})
}

// tickPoints is the check mark on a 24-unit grid.
func tickPoints() [3]f32.Point {
	return [3]f32.Point{{X: 4.6, Y: 12.6}, {X: 9.6, Y: 17.4}, {X: 19.4, Y: 6.6}}
}

// tickPolyline is the part of the check mark drawn at t (0–1) of its
// length, on the 24-unit grid.
func tickPolyline(t float32) []f32.Point {
	pts := tickPoints()
	l1, l2 := pts[1].Sub(pts[0]), pts[2].Sub(pts[1])
	d1, d2 := float32(len32(l1)), float32(len32(l2))
	rem := t * (d1 + d2)
	if rem <= d1 {
		return []f32.Point{pts[0], pts[0].Add(l1.Mul(rem / d1))}
	}
	return []f32.Point{pts[0], pts[1], pts[1].Add(l2.Mul((rem - d1) / d2))}
}

func len32(p f32.Point) float64 {
	return math.Hypot(float64(p.X), float64(p.Y))
}

// FieldOpts configures a text field.
type FieldOpts struct {
	Large    bool          // 40 dp (sign-in)
	Trailing layout.Widget // e.g. a reveal button
	Leading  *Icon         // e.g. a magnifying glass (a search field: capsule-shaped)
}

// textField is a single-line editor: rounded, with an edge that turns into
// a soft accent glow when focused.
func (u *UI) textField(gtx layout.Context, ed *widget.Editor, hint string, o FieldOpts) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	focused := gtx.Focused(ed)
	if focused {
		u.typingNext = true
	}
	h, ts := gtx.Dp(32), tsBody
	if o.Large {
		h, ts = gtx.Dp(40), TypeStyle{15, 20, tsBody.Weight}
	}
	a := u.anim(ed)
	a.Focus.set(focused, gtx.Now)
	ft := a.Focus.value(gtx, 180*time.Millisecond, u.reduceMotion())
	m := op.Record(gtx.Ops)
	d := layout.Inset{Left: gap3, Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = h
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if o.Leading == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.icon(gtx, o.Leading, 15, colTextSecondary, false)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
					e := material.Editor(u.th, ed, hint)
					e.Color, e.HintColor, e.SelectionColor = colText, colTextSecondary, colorAlpha(colAccent, 0x60)
					e.TextSize = ts.Size
					return e.Layout(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if o.Trailing == nil {
					return layout.Dimensions{Size: image.Pt(gtx.Dp(gap2), 0)}
				}
				return o.Trailing(gtx)
			}),
		)
	})
	cl := m.Stop()
	rect := image.Rectangle{Max: d.Size}
	r := gtx.Dp(rField)
	if o.Leading != nil {
		r = d.Size.Y / 2
	}
	if ft > 0 {
		g := gtx.Dp(3)
		glow := image.Rectangle{Min: image.Pt(-g, -g), Max: d.Size.Add(image.Pt(g, g))}
		paint.FillShape(gtx.Ops, colorAlpha(colFocus, uint8(120*ft)), clip.UniformRRect(glow, r+g).Op(gtx.Ops))
	}
	fill := pick(curPalette.Dark, colControl, rgb(0xFFFFFF))
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(rect, r).Op(gtx.Ops))
	edge := lerpColor(colControlEdge, colAccent, ft)
	paint.FillShape(gtx.Ops, edge, clip.Stroke{Path: clip.UniformRRect(rect, r).Path(gtx.Ops), Width: float32(max(1, gtx.Dp(1)))}.Op())
	cl.Add(gtx.Ops)
	return d
}

// popupButton is a capsule that opens a menu: label, then up/down chevrons.
func (u *UI) popupButton(gtx layout.Context, b *widget.Clickable, label string, ic *Icon) layout.Dimensions {
	return u.button(gtx, b, label, BtnOpts{Variant: Secondary, Icon: ic, Trail: icDropDown})
}

// group is an inset-grouped list: rows on a rounded surface with hairlines
// between them (Preferences, the inspector).
func (u *UI) group(gtx layout.Context, rows ...layout.Widget) layout.Dimensions {
	return u.groupFill(gtx, colSurface, rows...)
}

// panelGroupFill is a group's colour inside a floating panel (the panel is
// elevated: a surface-coloured group would vanish on it in light mode).
func panelGroupFill() color.NRGBA { return pick(curPalette.Dark, colControl, colBg) }

// groupFill is group with its own fill.
func (u *UI) groupFill(gtx layout.Context, fill color.NRGBA, rows ...layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	type placed struct {
		c op.CallOp
		h int
	}
	ps := make([]placed, 0, len(rows))
	total := 0
	for _, row := range rows {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min.Y = 0
		d := row(g)
		ps = append(ps, placed{m.Stop(), d.Size.Y})
		total += d.Size.Y
	}
	w := gtx.Constraints.Max.X
	paint.FillShape(gtx.Ops, fill, clip.UniformRRect(image.Rect(0, 0, w, total), gtx.Dp(rGroup)).Op(gtx.Ops))
	y := 0
	line := max(1, gtx.Dp(1))
	for i, p := range ps {
		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		p.c.Add(gtx.Ops)
		off.Pop()
		y += p.h
		if i < len(ps)-1 {
			sep := colSeparator
			if fill != colSurface { // a group in a panel: the hairline must show on its fill
				sep = pick(curPalette.Dark, colControlPressed, colSeparator)
			}
			paint.FillShape(gtx.Ops, sep, clip.Rect(image.Rect(gtx.Dp(gap3), y-line/2, w, y-line/2+line)).Op())
		}
	}
	return layout.Dimensions{Size: image.Pt(w, total)}
}

// formRow is one row of a group: title (and description) at the left, a
// control at the right, at least 44 dp tall.
func (u *UI) formRow(gtx layout.Context, title, desc string, control layout.Widget) layout.Dimensions {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	return layout.Inset{Left: gap3, Right: gap3, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = gtx.Dp(44 - 12) // 44 dp with the padding
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return vcenter(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.switchText(gtx, title, desc, colText, colTextSecondary)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if control == nil {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, control)
				})
			}),
		)
	})
}

// toolbarGroup is a capsule holding toolbar items. In the app it is glass
// with a soft shadow; over video (onVideo) it shows the blurred picture
// under it — video is the video's rectangle relative to the group's
// top-left.
func (u *UI) toolbarGroup(gtx layout.Context, onVideo bool, b *backdrop, video image.Rectangle, items ...layout.Widget) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	children := make([]layout.FlexChild, len(items))
	for i, it := range items {
		children[i] = layout.Rigid(it)
	}
	m := op.Record(gtx.Ops)
	d := layout.UniformInset(2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	cl := m.Stop()
	r := unit.Dp(float32(d.Size.Y) / 2 / gtx.Metric.PxPerDp)
	if onVideo {
		u.videoGlass(gtx, b, video, image.Rectangle{Max: d.Size}, r)
	} else {
		u.shadow(gtx, d.Size, r, u.shadowSm())
		u.glass(gtx, d.Size, r, colElevated)
	}
	cl.Add(gtx.Ops)
	return d
}

// videoGroup is a glass capsule over video, placed by place (given its
// size) in the video area's coordinates; video is where the picture is
// drawn there. Its items lay out in a row.
func (u *UI) videoGroup(gtx layout.Context, b *backdrop, video image.Rectangle, place func(size image.Point) image.Point, items ...layout.Widget) image.Rectangle {
	g := gtx
	g.Constraints.Min = image.Point{}
	children := make([]layout.FlexChild, len(items))
	for i, it := range items {
		children[i] = layout.Rigid(it)
	}
	m := op.Record(gtx.Ops)
	d := layout.UniformInset(2).Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
	c := m.Stop()
	at := place(d.Size)
	off := op.Offset(at).Push(gtx.Ops)
	r := unit.Dp(float32(d.Size.Y) / 2 / gtx.Metric.PxPerDp)
	u.videoGlass(gtx, b, video.Sub(at), image.Rectangle{Max: d.Size}, r)
	c.Add(gtx.Ops)
	off.Pop()
	return image.Rectangle{Min: at, Max: at.Add(d.Size)}
}

// groupDivider is a thin line between groups of controls in a capsule.
func groupDivider(gtx layout.Context) layout.Dimensions {
	w, h := max(1, gtx.Dp(1)), gtx.Dp(18)
	m := gtx.Dp(6)
	paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 40}, clip.Rect(image.Rect(m, 0, m+w, h)).Op())
	return layout.Dimensions{Size: image.Pt(2*m+w, h)}
}

// onAccentDim is secondary text on an accent fill.
// It is the full text colour: dimmed, it falls below 4.5:1 on the fill.
func onAccentDim() color.NRGBA { return colOnAccent }

// sliderTrack is a slider's unfilled track.
// It must show (≥ 1.5:1) on surfaces, panel groups and panels alike.
func sliderTrack() color.NRGBA { return pick(curPalette.Dark, rgb(0x5A5A60), rgb(0xBDBDC3)) }

// appMarkGlyph is the camera on the app mark.
// It is the accent's own text colour, so it shows on yellow and green too.
func appMarkGlyph() color.NRGBA { return colOnAccent }
