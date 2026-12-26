package gui

import (
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
)

// MenuItem is one entry of a menu.
type MenuItem struct {
	Label            string
	Icon             *widget.Icon
	Danger, Selected bool
	Disabled         bool // shown, not pickable (e.g. the account's email)
}

type menuState struct {
	owner   *widget.Clickable
	items   []MenuItem
	pick    func(i int)
	side    TipSide
	btns    []widget.Clickable
	list    widget.List
	catcher bool // the window-wide click catcher's tag
	focus   int  // item to focus on the next frame; -1 none
	drawn   bool // its owner drew it this frame
	frame   int  // the frame it opened in
}

// openMenu opens a menu under (or above) owner; pick runs with the chosen
// item. Opening it again while open closes it.
func (u *UI) openMenu(owner *widget.Clickable, items []MenuItem, pick func(i int), side TipSide) {
	if u.menu.owner == owner {
		u.closeMenu()
		return
	}
	first := 0
	for i, it := range items {
		if it.Selected {
			first = i
		}
	}
	for first < len(items) && items[first].Disabled {
		first++
	}
	u.menu = menuState{owner: owner, items: items, pick: pick, side: side, btns: make([]widget.Clickable, len(items)), focus: first, frame: u.frameNo}
	u.redraw()
}

// chooseMenu picks item i of the open menu, as a click on it does.
func (u *UI) chooseMenu(i int) {
	pick := u.menu.pick
	if u.menu.owner == nil || i < 0 || i >= len(u.menu.items) || u.menu.items[i].Disabled {
		return
	}
	u.closeMenu()
	if pick != nil {
		pick(i)
	}
}

// closeMenu closes an open menu and gives the focus back to its owner.
func (u *UI) closeMenu() bool {
	if u.menu.owner == nil {
		return false
	}
	u.refocus = u.menu.owner
	u.menu = menuState{}
	u.redraw()
	return true
}

// menuAnchor draws the open menu of owner (laid out just before, with size)
// on top of everything.
func (u *UI) menuAnchor(gtx layout.Context, owner *widget.Clickable, size image.Point) {
	m := &u.menu
	if m.owner != owner {
		return
	}
	m.drawn = true
	for i := range m.btns {
		if m.btns[i].Clicked(gtx) && !m.items[i].Disabled {
			u.chooseMenu(i)
			return
		}
	}
	u.menuKeys(gtx)
	if m.focus >= 0 && m.focus < len(m.btns) {
		u.focusTo(gtx, &m.btns[m.focus])
		m.focus = -1
	}
	rec := op.Record(gtx.Ops)
	pm := op.Record(gtx.Ops)
	pgtx := gtx
	pgtx.Constraints = layout.Constraints{Min: image.Pt(max(size.X, gtx.Dp(200)), 0), Max: image.Pt(max(size.X, gtx.Dp(320)), gtx.Dp(320))}
	pd := layout.UniformInset(gap1).Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
		m.list.Axis = layout.Vertical
		return m.list.Layout(gtx, len(m.items), func(gtx layout.Context, i int) layout.Dimensions {
			return u.menuRow(gtx, i)
		})
	})
	pc := pm.Stop()
	y := size.Y + gtx.Dp(4)
	if m.side == TipAbove {
		y = -pd.Size.Y - gtx.Dp(4)
	}
	off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
	rect := image.Rectangle{Max: pd.Size}
	paint.FillShape(gtx.Ops, colElevated, clip.UniformRRect(rect, gtx.Dp(rButton)).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colSeparator, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(rButton)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
	area := clip.Rect(rect).Push(gtx.Ops)
	event.Op(gtx.Ops, &m.list) // the menu swallows the pointer
	pc.Add(gtx.Ops)
	area.Pop()
	off.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

func (u *UI) menuRow(gtx layout.Context, i int) layout.Dimensions {
	m := &u.menu
	it := m.items[i]
	b := &m.btns[i]
	g := gtx
	if it.Disabled {
		g = gtx.Disabled()
	}
	return b.Layout(g, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(it.Label).Add(gtx.Ops)
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(36))
		fg := colText
		switch {
		case it.Danger:
			fg = colError
		case it.Disabled:
			fg = colTextSecondary
		}
		rm := op.Record(gtx.Ops)
		d := layout.Inset{Left: gap3, Right: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic := it.Icon
					if it.Selected {
						ic = icCheck
					}
					gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
					if ic == nil {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}
					c := fg
					if it.Selected {
						c = colAccentText
					}
					return ic.Layout(gtx, c)
				}),
				layout.Rigid(layout.Spacer{Width: gap3}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, u.text(tsBody, fg, it.Label).Layout) // centred in the row
				}),
			)
		})
		rc := rm.Stop()
		if (b.Hovered() || u.focusable(gtx, b)) && gtx.Enabled() {
			paint.FillShape(gtx.Ops, colControlPressed, clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(rControl)).Op(gtx.Ops))
		}
		rc.Add(gtx.Ops)
		u.focusRing(gtx, b, d.Size, rControl)
		return d
	})
}

// menuKeys moves through the menu with Up/Down/Home/End.
func (u *UI) menuKeys(gtx layout.Context) {
	m := &u.menu
	names := []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameHome, key.NameEnd}
	for i := range m.btns {
		var fs []event.Filter
		for _, n := range names {
			fs = append(fs, key.Filter{Focus: &m.btns[i], Name: n})
		}
		for {
			ev, ok := gtx.Event(fs...)
			if !ok {
				break
			}
			e, ok := ev.(key.Event)
			if !ok || e.State != key.Press {
				continue
			}
			next := i
			step := 1
			switch e.Name {
			case key.NameUpArrow:
				next, step = i-1, -1
			case key.NameDownArrow:
				next = i + 1
			case key.NameHome:
				next = 0
			case key.NameEnd:
				next, step = len(m.btns)-1, -1
			}
			for next >= 0 && next < len(m.items) && m.items[next].Disabled {
				next += step
			}
			if next >= 0 && next < len(m.btns) {
				u.kbd = true
				u.focusTo(gtx, &m.btns[next])
			}
		}
	}
}

// dropOrphanMenu closes a menu whose owner wasn't drawn this frame (the
// screen changed, the window narrowed): an invisible menu would eat the
// next click.
func (u *UI) dropOrphanMenu() {
	if u.menu.owner != nil && !u.menu.drawn && u.menu.frame < u.frameNo {
		u.menu = menuState{}
	}
}

// layoutMenuCatcher lays a window-wide catcher under an open menu: a press
// outside the menu closes it and goes no further.
func (u *UI) layoutMenuCatcher(gtx layout.Context) {
	if u.menu.owner == nil {
		return
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &u.menu.catcher, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			u.closeMenu()
			return
		}
	}
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.menu.catcher)
}

// Dialog is a modal question.
type Dialog struct {
	Title, Text string
	Confirm     string // the confirm button's label
	Cancel      string // "" → "Cancel"
	Danger      bool   // the confirm button is a Danger button and Cancel is the default
	Body        func(gtx layout.Context) layout.Dimensions
	OnConfirm   func()
	NoCancel    bool // an information dialog: only the confirm button
}

type dialogState struct {
	d          *Dialog
	ok, cancel widget.Clickable
	scrim      tapArea
	panel      bool // the panel's pointer tag
	focus      bool // focus the default button on the next frame
	list       widget.List
}

// openDialog shows d; the screen under it takes no input until it closes.
func (u *UI) openDialog(d Dialog) {
	u.dlg = dialogState{d: &d, focus: true}
	u.redraw()
}

// confirmDialog confirms the open dialog, as its confirm button does.
func (u *UI) confirmDialog() {
	if u.dlg.d == nil {
		return
	}
	f := u.dlg.d.OnConfirm
	u.closeDialog()
	if f != nil {
		f()
	}
}

// closeDialog cancels an open dialog.
func (u *UI) closeDialog() bool {
	if u.dlg.d == nil {
		return false
	}
	u.dlg = dialogState{}
	u.redraw()
	return true
}

// modal reports whether a dialog is open (the screen is inert).
func (u *UI) modal() bool { return u.dlg.d != nil }

func (u *UI) layoutDialog(gtx layout.Context) {
	s := &u.dlg
	d := s.d
	if d == nil {
		return
	}
	if s.ok.Clicked(gtx) {
		u.confirmDialog()
		return
	}
	if s.cancel.Clicked(gtx) || s.scrim.tapped(gtx) {
		u.closeDialog()
		return
	}
	if s.focus {
		s.focus = false
		def := &s.ok
		if d.Danger && !d.NoCancel {
			def = &s.cancel
		}
		u.focusTo(gtx, def)
	}
	paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: gtx.Constraints.Max}.Op())
	s.scrim.layout(gtx, gtx.Constraints.Max)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(440))
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Max.Y -= gtx.Dp(32)
		m := op.Record(gtx.Ops)
		dims := layout.UniformInset(gap6).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsTitle, colText, d.Title)
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if d.Text == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.text(tsBody, colTextSecondary, d.Text)
						l.MaxLines = 6
						return l.Layout(gtx)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if d.Body == nil {
						return layout.Dimensions{}
					}
					gtx.Constraints.Min.Y = 0
					return layout.Inset{Top: gap4}.Layout(gtx, d.Body)
				}),
				layout.Rigid(layout.Spacer{Height: gap6}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if d.NoCancel {
									return layout.Dimensions{}
								}
								label := d.Cancel
								if label == "" {
									label = "Cancel"
								}
								return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &s.cancel, label, BtnOpts{Variant: Secondary})
								})
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								v := Primary
								if d.Danger {
									v = Danger
								}
								return u.button(gtx, &s.ok, d.Confirm, BtnOpts{Variant: v})
							}),
						)
					})
				}),
			)
		})
		c := m.Stop()
		rect := image.Rectangle{Max: dims.Size}
		paint.FillShape(gtx.Ops, colElevated, clip.UniformRRect(rect, gtx.Dp(rCard)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, colSeparator, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(rCard)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
		area := clip.Rect(rect).Push(gtx.Ops)
		event.Op(gtx.Ops, &s.panel) // clicks on the panel don't reach the scrim
		c.Add(gtx.Ops)
		area.Pop()
		return dims
	})
}

// SheetSide is where a sheet slides in from.
type SheetSide int

const (
	SheetLeft SheetSide = iota
	SheetRight
	SheetBottom
)

// sheet draws a panel sliding in from side over a scrim, while f is on (and
// while it slides out). The caller closes it when scrim is clicked. The
// panel swallows the pointer.
func (u *UI) sheet(gtx layout.Context, side SheetSide, f *fade, scrim *tapArea, panelTag event.Tag, w layout.Widget) {
	v := f.value(gtx, 200*time.Millisecond, u.reduceMotion())
	if v <= 0 {
		return
	}
	paint.FillShape(gtx.Ops, colorAlpha(colScrim, uint8(float32(colScrim.A)*v)), clip.Rect{Max: gtx.Constraints.Max}.Op())
	scrim.layout(gtx, gtx.Constraints.Max)
	max := gtx.Constraints.Max
	var size image.Point
	switch side {
	case SheetBottom:
		size = image.Pt(max.X, max.Y*6/10)
	default:
		size = image.Pt(min(gtx.Dp(320), max.X-gtx.Dp(48)), max.Y)
	}
	pg := gtx
	pg.Constraints = layout.Exact(size)
	m := op.Record(gtx.Ops)
	w(pg)
	c := m.Stop()
	var at image.Point
	switch side {
	case SheetLeft:
		at = image.Pt(int(float32(-size.X)*(1-v)), 0)
	case SheetRight:
		at = image.Pt(max.X-int(float32(size.X)*v), 0)
	case SheetBottom:
		at = image.Pt(0, max.Y-int(float32(size.Y)*v))
	}
	off := op.Offset(at).Push(gtx.Ops)
	rect := image.Rectangle{Max: size}
	r := gtx.Dp(rCard)
	var rr clip.RRect
	switch side {
	case SheetLeft:
		rr = clip.RRect{Rect: rect, NE: r, SE: r}
	case SheetRight:
		rr = clip.RRect{Rect: rect, NW: r, SW: r}
	default:
		rr = clip.RRect{Rect: rect, NW: r, NE: r}
	}
	paint.FillShape(gtx.Ops, colSidebar, rr.Op(gtx.Ops))
	area := clip.Rect(rect).Push(gtx.Ops)
	event.Op(gtx.Ops, panelTag)
	c.Add(gtx.Ops)
	area.Pop()
	off.Pop()
}

// toastErr shows an error message for 6 s.
func (u *UI) toastErr(msg string) {
	u.toastIsErr = true
	u.toast, u.toastUntil = msg, u.d.Now().Add(6*time.Second)
	u.redraw()
}

// layoutToast draws the toast at the bottom centre, above the bottom bar.
func (u *UI) layoutToast(gtx layout.Context) {
	if u.toast == "" || !u.d.Now().Before(u.toastUntil) {
		u.toast, u.toastIsErr = "", false
		return
	}
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(u.toastUntil.Sub(u.d.Now()))})
	bottom := gap6
	if u.bottomBarShown {
		bottom += 64
	}
	layout.S.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Bottom: bottom, Left: gap4, Right: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
			gtx.Constraints.Min.X = 0
			m := op.Record(gtx.Ops)
			dims := layout.Inset{Top: 10, Bottom: 10, Left: gap4, Right: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !u.toastIsErr {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(18), gtx.Dp(18)))
							return icWarning.Layout(gtx, colError)
						})
					}),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.text(tsBody, colText, u.toast)
						l.MaxLines, l.Alignment = 3, text.Start
						return l.Layout(gtx)
					}),
				)
			})
			c := m.Stop()
			rect := image.Rectangle{Max: dims.Size}
			paint.FillShape(gtx.Ops, colControlPressed, clip.UniformRRect(rect, gtx.Dp(rButton)).Op(gtx.Ops))
			paint.FillShape(gtx.Ops, colSeparator, clip.Stroke{Path: clip.UniformRRect(rect, gtx.Dp(rButton)).Path(gtx.Ops), Width: float32(gtx.Dp(1))}.Op())
			c.Add(gtx.Ops)
			return dims
		})
	})
}

// tapArea takes clicks on an area without being focusable (scrims).
type tapArea struct{ click gesture.Click }

// tapped reports a click since the last frame.
func (t *tapArea) tapped(gtx layout.Context) bool {
	hit := false
	for {
		e, ok := t.click.Update(gtx.Source)
		if !ok {
			return hit
		}
		if e.Kind == gesture.KindClick {
			hit = true
		}
	}
}

func (t *tapArea) layout(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	t.click.Add(gtx.Ops)
}

var _ unit.Dp
