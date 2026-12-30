package gui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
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
	Icon             *Icon
	Shortcut         string // shown at the right ("S", "Ctrl+,")
	Danger, Selected bool
	Disabled         bool // shown, not pickable (e.g. the account's email)
	Separator        bool // a line between groups of items
}

type menuState struct {
	owner   *widget.Clickable // the button it opened from; nil for a context menu
	ctx     event.Tag         // the area of a context menu
	at      image.Point       // a context menu's corner, in its area's coordinates
	origin  image.Point       // the area's position in the window, when known
	hasOrig bool
	items   []MenuItem
	pick    func(i int)
	side    TipSide
	btns    []widget.Clickable
	list    widget.List
	view    int  // the list's height last frame
	catcher bool // the window-wide click catcher's tag
	focus   int  // item to focus on the next frame; -1 none
	drawn   bool // its owner drew it this frame
	frame   int  // the frame it opened in
	f       fade // opening (and, for the ghost, closing)
	sc      spring
}

// menuGhost is a closed menu fading out: drawn where it was, taking no
// input (clicks reach what is under it).
type menuGhost struct {
	m       menuState
	closing bool // the fade-out has started
	drawn   bool
	frame   int // the frame it was closed in
}

// ownerOrigin keys the window position of a menu's owner. It is its own
// pointer target: the owner's tag may already take presses (a context menu).
type ownerOrigin struct{ c *widget.Clickable }

func (m *menuState) open() bool { return m.owner != nil || m.ctx != nil }

// openMenu opens a menu under (or above) owner; pick runs with the chosen
// item. Opening it again while open closes it.
func (u *UI) openMenu(owner *widget.Clickable, items []MenuItem, pick func(i int), side TipSide) {
	if u.menu.owner == owner {
		u.closeMenu()
		return
	}
	u.menu = menuState{owner: owner, items: items, pick: pick, side: side, btns: make([]widget.Clickable, len(items)), focus: firstPickable(items), frame: u.frameNo}
	u.redraw()
}

// openContext opens a context menu at a point of an area (see contextMenu).
func (u *UI) openContext(tag event.Tag, at, origin image.Point, hasOrig bool, items []MenuItem, pick func(int)) {
	u.menu = menuState{ctx: tag, at: at, origin: origin, hasOrig: hasOrig, items: items, pick: pick,
		btns: make([]widget.Clickable, len(items)), focus: firstPickable(items), frame: u.frameNo}
	u.redraw()
}

func firstPickable(items []MenuItem) int {
	first := 0
	for i, it := range items {
		if it.Selected {
			first = i
		}
	}
	for first < len(items) && (items[first].Disabled || items[first].Separator) {
		first++
	}
	return first
}

// chooseMenu picks item i of the open menu, as a click on it does.
func (u *UI) chooseMenu(i int) {
	pick := u.menu.pick
	if !u.menu.open() || i < 0 || i >= len(u.menu.items) || u.menu.items[i].Disabled || u.menu.items[i].Separator {
		return
	}
	u.closeMenu()
	if pick != nil {
		pick(i)
	}
}

// closeMenu closes an open menu (it fades out) and gives the focus back to
// its owner.
func (u *UI) closeMenu() bool {
	if !u.menu.open() {
		return false
	}
	if u.menu.owner != nil {
		u.refocus = u.menu.owner
	} else if u.menu.ctx != nil {
		u.refocus = u.menu.ctx
	}
	if !u.reduceMotion() {
		u.menuGhost = menuGhost{m: u.menu, frame: u.frameNo}
	}
	u.menu = menuState{}
	u.redraw()
	return true
}

// menuAnchor draws the open menu of owner (laid out just before, with
// size) on top of everything.
func (u *UI) menuAnchor(gtx layout.Context, owner *widget.Clickable, size image.Point) {
	u.trackOrigin(gtx, ownerOrigin{owner}, size) // where the owner is: a menu flips to stay in the window
	if u.menu.owner == owner {
		u.drawMenu(gtx, &u.menu, size, true)
	} else if u.menuGhost.m.owner == owner {
		u.drawMenu(gtx, &u.menuGhost.m, size, false)
	}
}

// contextMenu gives an area of size area a right-click menu (also Shift+F10
// while tag, the area's focusable widget, has the focus). Call it after
// laying the area out; it takes no clicks from the area.
func (u *UI) contextMenu(gtx layout.Context, tag event.Tag, area image.Point, items func() []MenuItem, pick func(i int)) {
	ca := u.anim(tag)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: ca, Kinds: pointer.Press | pointer.Move | pointer.Enter})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		local := e.Position.Round()
		at := u.lastPtr
		if e.Kind == pointer.Press {
			at = u.lastPress // the press's own place, not where the pointer went on to
		}
		ca.origin, ca.hasOrigin = at.Sub(local), true
		if e.Kind == pointer.Press && e.Buttons.Contain(pointer.ButtonSecondary) {
			u.openContext(tag, local, ca.origin, true, items(), pick)
		}
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameF10, Required: key.ModShift})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			u.kbd = true
			u.openContext(tag, image.Pt(0, area.Y), ca.origin, ca.hasOrigin, items(), pick)
		}
	}
	st := clip.Rect{Max: area}.Push(gtx.Ops)
	pp := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, ca)
	pp.Pop()
	st.Pop()
	if u.menu.ctx == tag {
		u.drawMenu(gtx, &u.menu, image.Point{}, true)
	} else if u.menuGhost.m.ctx == tag {
		u.drawMenu(gtx, &u.menuGhost.m, image.Point{}, false)
	}
}

// drawMenu lays a menu out (deferred, on top of everything): live takes
// input; a ghost fades out and lets clicks through.
func (u *UI) drawMenu(gtx layout.Context, m *menuState, ownerSize image.Point, live bool) {
	reduce := u.reduceMotion()
	focus := -1 // the item focused in the menu's first frame
	if live {
		m.drawn = true
		for i := range m.btns {
			if m.btns[i].Clicked(gtx) && !m.items[i].Disabled && !m.items[i].Separator {
				u.chooseMenu(i)
				return
			}
		}
		u.menuKeys(gtx)
		if m.focus >= 0 && m.focus < len(m.btns) {
			if m.view > 0 { // a long menu scrolls to it: only an item on screen can take the focus
				ensureVisible(&m.list, m.focus, m.view)
			}
			u.focusTo(gtx, &m.btns[m.focus])
			if m.view == 0 {
				focus = m.focus
			}
			m.focus = -1
		}
		if !m.f.on {
			m.f.set(true, gtx.Now)
			m.sc.snap(0.96)
			m.sc.set(1)
		}
	} else {
		u.menuGhost.drawn = true
		if !u.menuGhost.closing {
			u.menuGhost.closing = true
			m.f.set(false, gtx.Now)
			if !m.sc.init {
				m.sc.snap(1)
			}
			m.sc.set(0.96)
		}
	}
	v := m.f.value(gtx, 140*time.Millisecond, reduce)
	if !live && v <= 0 {
		u.menuGhost = menuGhost{}
		return
	}
	rec := op.Record(gtx.Ops)
	pgtx := gtx
	if !live {
		pgtx = gtx.Disabled()
	}
	pgtx.Constraints = layout.Constraints{Min: image.Pt(max(ownerSize.X, gtx.Dp(200)), 0), Max: image.Pt(max(ownerSize.X, gtx.Dp(320)), gtx.Dp(360))}
	pm := op.Record(gtx.Ops)
	pd := layout.UniformInset(5).Layout(pgtx, func(gtx layout.Context) layout.Dimensions {
		m.list.Axis = layout.Vertical
		return m.list.Layout(gtx, len(m.items), func(gtx layout.Context, i int) layout.Dimensions {
			return u.menuRow(gtx, m, i)
		})
	})
	pc := pm.Stop()
	m.view = pd.Size.Y - 2*gtx.Dp(5)
	if p := m.list.Position; focus >= p.First+p.Count || focus == p.First+p.Count-1 && p.OffsetLast < 0 {
		m.focus = focus // it opened further down a long menu: again, now that the menu can scroll to it
		u.redraw()
	}
	// Where it goes: under or above its owner, or at a context menu's point
	// (flipped to stay in the window).
	var pos image.Point
	anchor := image.Point{} // the corner it grows from, relative to pos
	switch {
	case m.ctx != nil:
		pos = m.at
		if m.hasOrig {
			win := u.winSize
			wp := m.origin.Add(pos)
			if wp.X+pd.Size.X > win.X-gtx.Dp(4) {
				pos.X -= pd.Size.X
				anchor.X = pd.Size.X
			}
			if wp.Y+pd.Size.Y > win.Y-gtx.Dp(4) {
				pos.Y -= pd.Size.Y
				anchor.Y = pd.Size.Y
			}
			wp = m.origin.Add(pos)
			pos.X += max(0, gtx.Dp(4)-wp.X)
			pos.Y += max(0, gtx.Dp(4)-wp.Y)
		}
	default:
		above := image.Pt(0, -pd.Size.Y-gtx.Dp(4))
		below := image.Pt(0, ownerSize.Y+gtx.Dp(4))
		up := m.side == TipAbove
		if wa := u.anim(ownerOrigin{m.owner}); wa.hasOrigin && u.winSize.Y > 0 {
			// Flip to the side with room; keep it inside the window sideways.
			edge := gtx.Dp(4)
			fitsBelow := wa.origin.Y+below.Y+pd.Size.Y <= u.winSize.Y-edge
			fitsAbove := wa.origin.Y+above.Y >= edge
			if up && !fitsAbove && fitsBelow {
				up = false
			} else if !up && !fitsBelow && fitsAbove {
				up = true
			}
			if over := wa.origin.X + pd.Size.X - (u.winSize.X - edge); over > 0 {
				below.X, above.X = -over, -over
			}
		}
		if up {
			pos = above
			anchor.Y = pd.Size.Y
		} else {
			pos = below
		}
	}
	off := op.Offset(pos).Push(gtx.Ops)
	s := m.sc.value(gtx, springSnappy, reduce)
	tr := op.Affine(f32.AffineId().Scale(f32.Pt(float32(anchor.X), float32(anchor.Y)), f32.Pt(s, s))).Push(gtx.Ops)
	op_ := paint.PushOpacity(gtx.Ops, v)
	u.shadow(gtx, pd.Size, 12, u.shadowLg())
	u.panel(gtx, pd.Size, 12)
	if live {
		area := clip.Rect(image.Rectangle{Max: pd.Size}).Push(gtx.Ops)
		event.Op(gtx.Ops, &m.list) // the menu swallows the pointer
		pc.Add(gtx.Ops)
		area.Pop()
	} else {
		pp := pointer.PassOp{}.Push(gtx.Ops)
		pc.Add(gtx.Ops)
		pp.Pop()
	}
	op_.Pop()
	tr.Pop()
	off.Pop()
	op.Defer(gtx.Ops, rec.Stop())
}

func (u *UI) menuRow(gtx layout.Context, m *menuState, i int) layout.Dimensions {
	it := m.items[i]
	if it.Separator {
		h := gtx.Dp(9)
		y := h / 2
		paint.FillShape(gtx.Ops, colSeparator, clip.Rect(image.Rect(gtx.Dp(8), y, gtx.Constraints.Max.X-gtx.Dp(8), y+hairline(gtx))).Op())
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, h)}
	}
	b := &m.btns[i]
	g := gtx
	if it.Disabled {
		g = gtx.Disabled()
	}
	return b.Layout(g, func(gtx layout.Context) layout.Dimensions {
		semanticButton(gtx, it.Label)
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, gtx.Dp(28))
		hot := (b.Hovered() || u.focusable(gtx, b)) && gtx.Enabled()
		fg, sc := colText, colTextSecondary
		switch {
		case hot:
			fg, sc = colOnAccent, onAccentDim()
		case it.Danger:
			fg = colError
		case it.Disabled:
			fg = colTextSecondary
		}
		rm := op.Record(gtx.Ops)
		d := layout.Inset{Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					ic := it.Icon
					if it.Selected {
						ic = icCheck
					}
					if ic == nil {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(16), gtx.Dp(16))}
					}
					c := fg
					if it.Selected && !hot {
						c = colAccentText
					}
					return u.icon(gtx, ic, 16, c, false)
				}),
				layout.Rigid(layout.Spacer{Width: gap2}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, u.text(tsBody, fg, it.Label).Layout) // centred in the row
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if it.Shortcut == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return vcenter(gtx, u.text(tsCallout, sc, it.Shortcut).Layout) // on the label's line
					})
				}),
			)
		})
		rc := rm.Stop()
		if hot {
			paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rectangle{Max: d.Size}, gtx.Dp(6)).Op(gtx.Ops))
		}
		rc.Add(gtx.Ops)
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
			for next >= 0 && next < len(m.items) && (m.items[next].Disabled || m.items[next].Separator) {
				next += step
			}
			if next >= 0 && next < len(m.btns) {
				u.kbd = true
				m.focus = next
			}
		}
	}
}

// dropOrphanMenu closes a menu whose owner wasn't drawn this frame (the
// screen changed, the window narrowed): an invisible menu would eat the
// next click. A ghost whose owner is gone just ends.
func (u *UI) dropOrphanMenu() {
	if u.menu.open() && !u.menu.drawn && u.menu.frame < u.frameNo {
		u.menu = menuState{}
	}
	if !u.menuGhost.drawn && u.menuGhost.frame < u.frameNo {
		u.menuGhost = menuGhost{}
	}
}

// layoutMenuCatcher lays a window-wide catcher under an open menu: a press
// outside the menu closes it and goes no further.
func (u *UI) layoutMenuCatcher(gtx layout.Context) {
	if !u.menu.open() {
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
	NoCancel    bool    // an information dialog: only the confirm button
	Width       unit.Dp // 0: an alert's 320 dp; wider for lists
	NoIcon      bool    // no app mark (content dialogs)
}

type dialogState struct {
	d          *Dialog
	ok, cancel widget.Clickable
	scrim      tapArea
	panel      bool // the panel's pointer tag
	focus      bool // focus the default button on the next frame
	list       widget.List
	f          fade   // scrim and panel opacity
	sc         spring // panel scale
	closing    bool   // a ghost fading out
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

// closeDialog cancels an open dialog; it fades out taking no input.
func (u *UI) closeDialog() bool {
	if u.dlg.d == nil {
		return false
	}
	if !u.reduceMotion() {
		g := u.dlg
		g.closing = true
		u.dlgGhost = &g
	}
	u.dlg = dialogState{}
	u.redraw()
	return true
}

// modal reports whether a dialog or Preferences is open (the screen is
// inert).
func (u *UI) modal() bool { return u.dlg.d != nil || u.prefs.open || u.switcher.open }

func (u *UI) layoutDialog(gtx layout.Context) {
	if g := u.dlgGhost; g != nil {
		if u.dlg.d != nil || !u.drawDialog(gtx, g) {
			u.dlgGhost = nil
		}
	}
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
	u.drawDialog(gtx, s)
}

// drawDialog draws a dialog in the macOS alert layout: app mark, centred
// title and text, then equal-width capsule buttons. It scales in with a
// bounce over a fading scrim; a closing one (a ghost) fades out and takes
// no input. It reports whether anything is still shown.
func (u *UI) drawDialog(gtx layout.Context, s *dialogState) bool {
	d := s.d
	reduce := u.reduceMotion()
	if !s.closing && !s.f.on {
		s.f.set(true, gtx.Now)
		s.sc.snap(0.94)
		s.sc.set(1)
	}
	if s.closing && s.f.on {
		s.f.set(false, gtx.Now)
	}
	dur := 160 * time.Millisecond
	if s.closing {
		dur = 120 * time.Millisecond
	}
	v := s.f.value(gtx, dur, reduce)
	if s.closing && v <= 0 {
		return false
	}
	scale := float32(1)
	if !s.closing {
		scale = s.sc.value(gtx, springBouncy, reduce)
	}
	if s.closing {
		gtx = gtx.Disabled()
	}
	scrimA := pick[float32](curPalette.Dark, 0.35, 0.2)
	paint.FillShape(gtx.Ops, color.NRGBA{A: uint8(255 * scrimA * v)}, clip.Rect{Max: gtx.Constraints.Max}.Op())
	if !s.closing {
		s.scrim.layout(gtx, gtx.Constraints.Max)
	}
	win := gtx.Constraints.Max
	width := gtx.Dp(320)
	if d.Width > 0 {
		width = gtx.Dp(d.Width)
	}
	if win.X < gtx.Dp(400) {
		width = gtx.Dp(260)
	}
	width = min(width, win.X-gtx.Dp(24))
	gg := gtx
	gg.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, win.Y-gtx.Dp(32))}
	m := op.Record(gtx.Ops)
	dims := layout.UniformInset(gap5).Layout(gg, func(gtx layout.Context) layout.Dimensions {
		inner := gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if d.NoIcon {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 48) })
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.text(tsTitle, colText, d.Title)
				l.MaxLines, l.Alignment = 3, text.Middle
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if d.Text == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.text(TypeStyle{13, 18, tsBody.Weight}, colTextSecondary, d.Text)
					l.MaxLines, l.Alignment = 8, text.Middle
					return l.Layout(gtx)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if d.Body == nil {
					return layout.Dimensions{}
				}
				gtx.Constraints.Min = image.Pt(inner, 0)
				return layout.Inset{Top: gap4}.Layout(gtx, d.Body)
			}),
			layout.Rigid(layout.Spacer{Height: gap5}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.dialogButtons(gtx, s, inner)
			}),
		)
	})
	c := m.Stop()
	at := image.Pt((win.X-dims.Size.X)/2, (win.Y-dims.Size.Y)/2)
	off := op.Offset(at).Push(gtx.Ops)
	ctr := f32.Pt(float32(dims.Size.X)/2, float32(dims.Size.Y)/2)
	tr := op.Affine(f32.AffineId().Scale(ctr, f32.Pt(scale, scale))).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, v)
	u.shadow(gtx, dims.Size, rPanel, u.shadowLg())
	u.panel(gtx, dims.Size, rPanel)
	if s.closing {
		pp := pointer.PassOp{}.Push(gtx.Ops)
		c.Add(gtx.Ops)
		pp.Pop()
	} else {
		area := clip.Rect(image.Rectangle{Max: dims.Size}).Push(gtx.Ops)
		event.Op(gtx.Ops, &s.panel) // clicks on the panel don't reach the scrim
		c.Add(gtx.Ops)
		area.Pop()
	}
	opa.Pop()
	tr.Pop()
	off.Pop()
	return true
}

// dialogButtons lays out Cancel and the confirm button at equal widths,
// side by side (stacked when narrow), Cancel first.
func (u *UI) dialogButtons(gtx layout.Context, s *dialogState, width int) layout.Dimensions {
	d := s.d
	v := Primary
	if d.Danger {
		v = Destructive
	}
	cancel := d.Cancel
	if cancel == "" {
		cancel = "Cancel"
	}
	ok := func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, &s.ok, d.Confirm, BtnOpts{Variant: v, Wide: true})
	}
	cn := func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, &s.cancel, cancel, BtnOpts{Variant: Secondary, Wide: true})
	}
	gtx.Constraints = layout.Exact(image.Pt(width, gtx.Constraints.Max.Y))
	gtx.Constraints.Min.Y = 0
	if d.NoCancel {
		return ok(gtx)
	}
	if width < gtx.Dp(220) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(ok),
			layout.Rigid(layout.Spacer{Height: gap2}.Layout),
			layout.Rigid(cn))
	}
	return layout.Flex{}.Layout(gtx,
		layout.Flexed(1, cn),
		layout.Rigid(layout.Spacer{Width: gap2}.Layout),
		layout.Flexed(1, ok))
}

// SheetSide is where a sheet slides in from.
type SheetSide int

const (
	SheetLeft SheetSide = iota
	SheetRight
	SheetBottom
)

// sheetState is one sliding panel: whether it's wanted, its slide, its
// scrim and panel tags, and where the keyboard focus came from.
type sheetState struct {
	on      bool
	f       fade
	scrim   tapArea
	panel   bool      // the panel's pointer tag
	opener  event.Tag // gets the focus back when it closes
	focusIn bool      // move the focus into it at the next frame
	wasOn   bool
}

// set shows or hides the sheet.
func (s *sheetState) set(on bool, now time.Time) {
	s.on = on
	s.f.set(on, now)
}

// toggle shows or hides it; opener (may be nil) gets the focus back.
func (s *sheetState) toggle(u *UI, opener event.Tag) {
	if !s.on {
		s.opener = opener
	}
	s.on = !s.on
	u.redraw()
}

// sheet draws a panel sliding in from side over a scrim while st is on
// (and while it slides out, taking no input then). The caller closes it
// when its scrim is tapped. Opened from the keyboard, the focus moves to
// firstTag; when it closes, the focus goes back to its opener.
func (u *UI) sheet(gtx layout.Context, side SheetSide, st *sheetState, firstTag event.Tag, w layout.Widget) {
	st.f.set(st.on, gtx.Now)
	switch {
	case st.on && !st.wasOn:
		st.focusIn = u.kbd && firstTag != nil
	case !st.on && st.wasOn:
		if st.opener != nil && u.kbd {
			u.refocus = st.opener
		}
		st.opener = nil
	}
	st.wasOn = st.on
	v := st.f.value(gtx, 240*time.Millisecond, u.reduceMotion())
	if v <= 0 {
		return
	}
	closing := !st.on
	if closing {
		gtx = gtx.Disabled()
	}
	paint.FillShape(gtx.Ops, colorAlpha(colScrim, uint8(float32(colScrim.A)*v*0.6)), clip.Rect{Max: gtx.Constraints.Max}.Op())
	if !closing {
		st.scrim.layout(gtx, gtx.Constraints.Max)
	}
	mx := gtx.Constraints.Max
	var size image.Point
	switch side {
	case SheetBottom:
		size = image.Pt(mx.X, mx.Y*6/10)
	default:
		size = image.Pt(min(gtx.Dp(320), mx.X-gtx.Dp(48)), mx.Y)
	}
	pg := gtx
	pg.Constraints = layout.Exact(size)
	m := op.Record(gtx.Ops)
	w(pg)
	c := m.Stop()
	if st.focusIn && !closing {
		st.focusIn = false
		u.focusTo(gtx, firstTag)
	}
	var at image.Point
	switch side {
	case SheetLeft:
		at = image.Pt(int(float32(-size.X)*(1-v)), 0)
	case SheetRight:
		at = image.Pt(mx.X-int(float32(size.X)*v), 0)
	case SheetBottom:
		at = image.Pt(0, mx.Y-int(float32(size.Y)*v))
	}
	off := op.Offset(at).Push(gtx.Ops)
	rect := image.Rectangle{Max: size}
	r := gtx.Dp(rPanel)
	var rr clip.RRect
	switch side {
	case SheetLeft:
		rr = clip.RRect{Rect: rect, NE: r, SE: r}
	case SheetRight:
		rr = clip.RRect{Rect: rect, NW: r, SW: r}
	default:
		rr = clip.RRect{Rect: rect, NW: r, NE: r}
	}
	paint.FillShape(gtx.Ops, colElevated, rr.Op(gtx.Ops))
	if closing {
		pp := pointer.PassOp{}.Push(gtx.Ops)
		c.Add(gtx.Ops)
		pp.Pop()
	} else {
		area := clip.Rect(rect).Push(gtx.Ops)
		event.Op(gtx.Ops, &st.panel)
		c.Add(gtx.Ops)
		area.Pop()
	}
	off.Pop()
}

// toastErr shows an error message for 6 s.
func (u *UI) toastErr(msg string) {
	u.toastIsErr = true
	u.toast, u.toastUntil = msg, u.d.Now().Add(6*time.Second)
	u.redraw()
}

// layoutToast draws the toast: a HUD capsule at the bottom centre that
// rises and fades in, and fades out at its end.
func (u *UI) layoutToast(gtx layout.Context) {
	if u.toast == "" || !u.d.Now().Before(u.toastUntil) {
		u.toast, u.toastIsErr = "", false
		u.toastFade = fade{}
		u.toastRect = image.Rectangle{}
		return
	}
	left := u.toastUntil.Sub(u.d.Now())
	const out = 180 * time.Millisecond
	if left > out {
		u.toastFade.set(true, gtx.Now)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(left - out)})
	} else {
		u.toastFade.set(false, gtx.Now)
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(left)})
	}
	v := u.toastFade.value(gtx, out, u.reduceMotion())
	if v <= 0 && left <= out {
		return
	}
	bottom := max(gtx.Dp(gap6), u.toastLift)
	g := gtx
	g.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(560))
	g.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 10, Bottom: 10, Left: gap4, Right: gap5}.Layout(g, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				ic, c := icCheck, colAccentText
				if u.toastIsErr {
					ic, c = icWarning, colError
				}
				return layout.Inset{Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.icon(gtx, ic, 18, c, false)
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
	win := gtx.Constraints.Max
	rise := int((1 - v) * float32(gtx.Dp(12)))
	at := image.Pt((win.X-dims.Size.X)/2, win.Y-bottom-dims.Size.Y+rise)
	u.toastRect = image.Rectangle{Min: at, Max: at.Add(dims.Size)}
	off := op.Offset(at).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, v)
	r := unitPx(gtx, min(dims.Size.Y/2, gtx.Dp(22)))
	u.shadow(gtx, dims.Size, r, u.shadowMd())
	u.panel(gtx, dims.Size, r)
	c.Add(gtx.Ops)
	opa.Pop()
	off.Pop()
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
