package gui

import (
	"image"
	"strings"
	"time"
	"unicode"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

// The sidebar (spec "Stage 7b: Shell"): a floating glass panel with the
// library (Live, Events), every camera, and the account.

const (
	sidebarDefaultW = 232
	sidebarMinW     = 200
	sidebarMaxW     = 320
	sidebarInset    = 8    // from the window's edges
	sidebarDockAt   = 1000 // dp: docked from this window width
)

type sidebarState struct {
	live, events, account widget.Clickable
	toggle                widget.Clickable // the toolbar's sidebar button
	badge                 badgeState       // the Events count pill (it pops when the count rises)
	hlRect                image.Rectangle  // the selection highlight, last frame (tests)
	dock                  spring           // 1 docked, 0 hidden (the content origin follows)
	dockWas, dockInit     bool
	dockAnim              bool    // the next docking change animates (a toggle, not a resize)
	dockV                 float32 // the docked sidebar's progress this frame (0 hidden, 1 docked)
	cams                  map[string]*widget.Clickable
	list                  widget.List
	hlY, hlH              spring // the selection highlight
	hlOn                  string // what it is on: "live", "events" or a camera's id
	show                  fade   // the overlay sliding in
	overlayOpen           bool
	scrim                 tapArea
	bg                    bool // the panel swallows clicks on its empty parts
	drag                  gesture.Drag
	dragFrom              float32           // the pointer x where a resize drag began
	dragW                 int               // the width when it began
	rows                  []image.Rectangle // Live, Events rows (sidebar coordinates), last frame
}

func (s *sidebarState) camBtn(id string) *widget.Clickable { return lazy(&s.cams, id) }

// sidebarW is the sidebar's width in dp.
func (u *UI) sidebarW() unit.Dp {
	w := u.d.Settings.SidebarW
	if w == 0 {
		w = sidebarDefaultW
	}
	return unit.Dp(min(max(w, sidebarMinW), sidebarMaxW))
}

// sidebarDocked reports whether the sidebar sits beside the content (wide
// windows, unless hidden; the camera view keeps its own choice, hidden at
// first, so its video is as large as possible).
func (u *UI) sidebarDocked() bool {
	if u.winW < sidebarDockAt || u.fullscreen && u.screen == ScreenCamera {
		return false
	}
	if u.screen == ScreenCamera {
		return u.d.Settings.SidebarInCamera
	}
	return !u.d.Settings.HideSidebar
}

// toggleSidebar shows or hides the sidebar (Ctrl+\ and the toolbar's
// button): on a wide window it docks or undocks (remembered); on a narrow
// one, or in fullscreen, it slides over the content.
func (u *UI) toggleSidebar() {
	switch {
	case u.winW < sidebarDockAt || u.fullscreen && u.screen == ScreenCamera:
		u.side.overlayOpen = !u.side.overlayOpen
	case u.screen == ScreenCamera:
		u.d.Settings.SidebarInCamera = !u.d.Settings.SidebarInCamera
		u.side.overlayOpen, u.side.dockAnim = false, true
		u.saveSettings()
	default:
		u.d.Settings.HideSidebar = !u.d.Settings.HideSidebar
		u.side.overlayOpen, u.side.dockAnim = false, true
		u.saveSettings()
	}
	u.redraw()
}

// closeSidebarOverlay closes the sliding sidebar (Esc, a pick).
func (u *UI) closeSidebarOverlay() bool {
	if !u.side.overlayOpen {
		return false
	}
	u.side.overlayOpen = false
	u.redraw()
	return true
}

// sidebarClicks handles the sidebar's buttons (before anything is laid out).
func (u *UI) sidebarClicks(gtx layout.Context) {
	s := &u.side
	if s.live.Clicked(gtx) {
		u.closeSidebarOverlay()
		u.goDest(DestLive)
	}
	if s.events.Clicked(gtx) {
		u.closeSidebarOverlay()
		u.goDest(DestEvents)
	}
	if s.account.Clicked(gtx) {
		u.openAccountMenu()
	}
	if s.toggle.Clicked(gtx) {
		u.toggleSidebar()
	}
	for id, b := range s.cams {
		if b.Clicked(gtx) {
			u.closeSidebarOverlay()
			u.OpenCamera(id)
		}
	}
}

// cameraMenu is the right-click menu of a camera (sidebar rows, tiles).
func (u *UI) cameraMenu(id string) ([]MenuItem, func(int)) {
	return []MenuItem{{Label: "Open", Icon: icCamera}, {Label: "Show in grid", Icon: icGrid}, {Label: "Info", Icon: icInfo}},
		func(i int) {
			u.closeSidebarOverlay()
			switch i {
			case 0:
				u.OpenCamera(id)
			case 1:
				u.showInGrid(id)
			case 2:
				u.OpenCamera(id)
				u.initPanel()
				u.cam.panelOpen = true
				u.cam.panelSheet.set(true, u.d.Now())
				u.setPanelTab(tabInfo)
			}
		}
}

// showInGrid opens the grid with this camera in it (in the last cell when
// it wasn't there).
func (u *UI) showInGrid(id string) {
	cells := gridCells(u.d.Account.Cameras(), u.d.Settings.Grid, u.gridLayout())
	ids := make([]string, len(cells))
	in := false
	for i, d := range cells {
		ids[i] = d.DeviceID
		in = in || d.DeviceID == id
	}
	if !in && len(ids) > 0 {
		ids[len(ids)-1] = id
		u.d.Settings.Grid = ids
		u.saveSettings()
		u.grid.cells = nil // rebuilt from the settings on entering
	}
	u.ShowGrid()
}

// layoutSidebar draws the sidebar panel of size (laid out at its origin).
func (u *UI) layoutSidebar(gtx layout.Context, size image.Point) {
	s := &u.side
	r := gtx.Dp(rPanel)
	if u.sidebarDocked() {
		u.shadow(gtx, size, rPanel, u.shadowMd())
		u.glass(gtx, size, rPanel, colSidebar)
	} else { // over content: solid, or the content shows through its text
		u.shadow(gtx, size, rPanel, u.shadowLg())
		u.glassA(gtx, size, rPanel, colSidebar, 1)
	}
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.bg)
	area.Pop()
	pad := gtx.Dp(10)
	y := gtx.Dp(14)

	// The app.
	{
		off := op.Offset(image.Pt(pad+gtx.Dp(4), y)).Push(gtx.Ops)
		g := gtx
		// Room for large text: a label is cut off at its maximum height.
		h := max(gtx.Dp(28), gtx.Sp(tsHeadline.Line)+gtx.Dp(4))
		g.Constraints = layout.Constraints{Max: image.Pt(size.X-2*pad, h)}
		layout.Flex{Alignment: layout.Middle}.Layout(g,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 26) }),
			layout.Rigid(layout.Spacer{Width: gap2}.Layout),
			layout.Flexed(1, u.text(tsHeadline, colText, "Tapo Viewer").Layout),
		)
		off.Pop()
		y += h + gtx.Dp(14)
	}

	rowW := size.X - 2*pad
	rowH := max(gtx.Dp(32), gtx.Sp(tsCallout.Line)+gtx.Dp(12))
	section := func(title string) {
		off := op.Offset(image.Pt(pad+gtx.Dp(8), y)).Push(gtx.Ops)
		g := gtx
		// Its letters go a little below the line height (the y of Library).
		g.Constraints = layout.Constraints{Max: image.Pt(rowW, gtx.Sp(tsSmall.Line)+gtx.Dp(6))}
		u.text(tsSmall, colTextSecondary, title).Layout(g)
		off.Pop()
		y += gtx.Sp(tsSmall.Line) + gtx.Dp(6)
	}

	s.badge.track(u.newEvents)

	// The library, with a highlight that slides between its rows.
	section("Library")
	cur := destOf(u.screen)
	sel := -1
	if u.screen != ScreenCamera {
		switch cur {
		case DestLive:
			sel = 0
		case DestEvents:
			sel = 1
		}
	}
	s.rows = s.rows[:0]
	libY := y
	rec := op.Record(gtx.Ops)
	for i, it := range []struct {
		b     *widget.Clickable
		ic    *Icon
		label string
		count int
	}{{&s.live, icLive, "Live", 0}, {&s.events, icBell, "Events", u.newEvents}} {
		off := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(rowW, rowH))
		u.sidebarRow(g, it.b, it.ic, nil, it.label, it.count, i == sel)
		off.Pop()
		s.rows = append(s.rows, image.Rect(pad, y, pad+rowW, y+rowH))
		y += rowH + gtx.Dp(2)
	}
	rows := rec.Stop()
	libBand := image.Rect(0, libY, size.X, y)
	u.navRects = u.navRects[:0]
	for _, rr := range s.rows {
		u.navRects = append(u.navRects, rr.Add(u.sidebarAt))
	}
	y += gtx.Dp(14)

	// The cameras (scrolling), then the account at the bottom.
	section("Cameras")
	footH := gtx.Dp(56)
	listH := size.Y - y - footH
	cams := u.d.Account.Cameras()
	shown := make([]tapo.Device, 0, len(cams))
	for _, d := range cams {
		if u.screen != ScreenCameras || u.cameraMatches(d.Name()) { // the search shows only on Cameras
			shown = append(shown, d)
		}
	}
	camSel := -1
	for i, d := range shown {
		if u.screen == ScreenCamera && u.cameraID == d.DeviceID {
			camSel = i
		}
	}
	var listOps op.CallOp
	listBand := image.Rect(0, y, size.X, y+max(listH, 0))
	if listH > 0 {
		lrec := op.Record(gtx.Ops)
		off := op.Offset(image.Pt(pad, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(rowW, listH))
		s.list.Axis = layout.Vertical
		s.list.Layout(g, len(shown), func(gtx layout.Context, i int) layout.Dimensions {
			d := shown[i]
			b := s.camBtn(d.DeviceID)
			gtx.Constraints = layout.Exact(image.Pt(rowW, rowH+gtx.Dp(2)))
			dims := layout.Inset{Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.sidebarRow(gtx, b, nil, &d, d.Name(), 0, u.screen == ScreenCamera && u.cameraID == d.DeviceID)
			})
			items, pick := u.cameraMenu(d.DeviceID)
			u.contextMenu(gtx, b, image.Pt(rowW, rowH), func() []MenuItem { return items }, pick)
			return dims
		})
		off.Pop()
		listOps = lrec.Stop()
	}

	// One selection highlight slides between all rows, Library and cameras
	// (drawn under them, clipped to their two bands).
	target, hasTarget, on := image.Rectangle{}, false, ""
	switch {
	case sel >= 0:
		target, hasTarget, on = s.rows[sel], true, [...]string{"live", "events"}[sel]
	case camSel >= 0 && listH > 0:
		pos := s.list.Position
		step := rowH + gtx.Dp(2)
		if camSel >= pos.First && camSel < pos.First+max(pos.Count, 1) {
			ty := listBand.Min.Y + (camSel-pos.First)*step - pos.Offset
			target, hasTarget, on = image.Rect(pad, ty, pad+rowW, ty+rowH), true, shown[camSel].DeviceID
		}
	}
	s.hlRect = image.Rectangle{}
	if hasTarget {
		reduce := u.reduceMotion()
		ty, th := float32(target.Min.Y), float32(target.Dy())
		if s.hlOn == on { // the same row, moved by a scroll or a resize: it moves along
			s.hlY.shift(ty - s.hlY.target())
			s.hlH.shift(th - s.hlH.target())
		} else {
			s.hlY.set(ty)
			s.hlH.set(th)
		}
		s.hlOn = on
		hy, hh := s.hlY.value(gtx, springSmooth, reduce), s.hlH.value(gtx, springSmooth, reduce)
		hl := image.Rect(pad, int(hy+0.5), pad+rowW, int(hy+hh+0.5))
		s.hlRect = hl
		fill := colAccent
		if u.unfocused {
			fill = curPalette.SelInactive
		}
		for _, band := range []image.Rectangle{libBand, listBand} {
			st := clip.Rect(band).Push(gtx.Ops)
			paint.FillShape(gtx.Ops, fill, clip.UniformRRect(hl, gtx.Dp(8)).Op(gtx.Ops))
			st.Pop()
		}
	} else {
		s.hlY, s.hlH, s.hlOn = spring{}, spring{}, "" // nothing selected (or scrolled away): it appears in place next time
	}
	rows.Add(gtx.Ops)
	if listH > 0 {
		listOps.Add(gtx.Ops)
	}

	// The account.
	{
		off := op.Offset(image.Pt(pad, size.Y-footH+gtx.Dp(8))).Push(gtx.Ops)
		paint.FillShape(gtx.Ops, colSeparator, clip.Rect(image.Rect(gtx.Dp(6), -gtx.Dp(8), rowW-gtx.Dp(6), -gtx.Dp(8)+hairline(gtx))).Op())
		g := gtx
		g.Constraints = layout.Exact(image.Pt(rowW, footH-gtx.Dp(16)))
		d := u.accountRow(g)
		u.menuAnchor(gtx, &s.account, d.Size)
		off.Pop()
	}

	// The edge drags to resize (docked only).
	if u.sidebarDocked() {
		u.sidebarResize(gtx, size)
	}
}

// sidebarRow is one row: an icon (or a camera's status dot), the label and
// an optional count; selected rows are drawn on the accent.
func (u *UI) sidebarRow(gtx layout.Context, b *widget.Clickable, ic *Icon, cam *tapo.Device, label string, count int, selected bool) layout.Dimensions {
	a := u.anim(b)
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(b.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		offline := false
		if cam != nil {
			a, _ := u.d.Feeds.Get(*cam, relay.QualitySD).Availability()
			offline = a == video.Offline
		}
		semantic.Button.Add(gtx.Ops)
		if offline {
			semantic.LabelOp(label + ", offline").Add(gtx.Ops)
		} else {
			semantic.LabelOp(label).Add(gtx.Ops)
		}
		semantic.SelectedOp(selected).Add(gtx.Ops)
		size := gtx.Constraints.Max
		rect := image.Rectangle{Max: size}
		fg, icc := colText, colAccentText
		if offline && !selected {
			fg = colTextSecondary
		}
		if selected && !u.unfocused { // on the accent highlight (layoutSidebar draws it)
			fg, icc = colOnAccent, colOnAccent
		} else if !selected && hv > 0 {
			paint.FillShape(gtx.Ops, colorAlpha(colControlHover, uint8(200*hv)), clip.UniformRRect(rect, gtx.Dp(8)).Op(gtx.Ops))
		}
		g := gtx
		g.Constraints = layout.Constraints{Min: image.Pt(size.X, size.Y), Max: size}
		layout.Inset{Left: gap2, Right: gap2}.Layout(g, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					onAccent := selected && !u.unfocused
					if cam != nil && offline { // a glyph, not only a colour
						c := colOffline
						if onAccent {
							c = colOnAccent
						}
						return u.icon(gtx, icOffline, 18, c, false)
					}
					if cam != nil {
						c := colLive
						if onAccent {
							c = colOnAccent
						}
						d := gtx.Dp(8)
						box := gtx.Dp(18)
						off := op.Offset(image.Pt((box-d)/2, (box-d)/2)).Push(gtx.Ops)
						paint.FillShape(gtx.Ops, c, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
						off.Pop()
						return layout.Dimensions{Size: image.Pt(box, box)}
					}
					return u.icon(gtx, ic, 18, icc, onAccent)
				}),
				layout.Rigid(layout.Spacer{Width: gap2}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return vcenter(gtx, u.text(tsCallout, fg, label).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if count <= 0 {
						return layout.Dimensions{}
					}
					return u.countPill(gtx, &u.side.badge, count, selected && !u.unfocused)
				}),
			)
		})
		u.focusRing(gtx, b, size, 8)
		return layout.Dimensions{Size: size}
	})
}

// countPill is a small red capsule with a count (unseen events).
// It is centred in its row and pops (springs down from 1.25) when the
// count rises.
func (u *UI) countPill(gtx layout.Context, b *badgeState, n int, onAccent bool) layout.Dimensions {
	gtx.Constraints.Min = image.Point{} // a row passes its height on
	s := b.pop.value(gtx, springBouncy, u.reduceMotion())
	m := op.Record(gtx.Ops)
	l := u.text(tsSmall, rgb(0xFFFFFF), badgeText(n))
	l.Font.Weight = font.SemiBold
	td := l.Layout(gtx)
	tc := m.Stop()
	h := max(gtx.Dp(18), td.Size.Y+gtx.Dp(2))
	w := max(h, td.Size.X+2*gtx.Dp(6))
	bg := colBadge
	if onAccent {
		bg = colorAlpha(rgb(0x000000), 70)
	}
	pm := op.Record(gtx.Ops)
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, h/2).Op(gtx.Ops))
	off := op.Offset(image.Pt((w-td.Size.X)/2, (h-td.Size.Y)/2)).Push(gtx.Ops)
	tc.Add(gtx.Ops)
	off.Pop()
	scaledCall(gtx, pm.Stop(), image.Pt(w, h), s)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// accountRow is the account at the bottom: an avatar with the initial,
// the email, and up/down chevrons (it opens the account menu).
func (u *UI) accountRow(gtx layout.Context) layout.Dimensions {
	s := &u.side
	email := u.d.Account.Status().Email
	a := u.anim(&s.account)
	return s.account.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		a.Hover.set(s.account.Hovered(), gtx.Now)
		hv := a.Hover.value(gtx, hoverDur, u.reduceMotion())
		semanticButton(gtx, "Account")
		size := gtx.Constraints.Max
		if hv > 0 {
			paint.FillShape(gtx.Ops, colorAlpha(colControlHover, uint8(200*hv)), clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(8)).Op(gtx.Ops))
		}
		layout.Inset{Left: 6, Right: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					d := gtx.Dp(28)
					paint.FillShape(gtx.Ops, colAccent, clip.Ellipse{Max: image.Pt(d, d)}.Op(gtx.Ops))
					ini := initial(email)
					m := op.Record(gtx.Ops)
					lg := gtx.Disabled()
					lg.Constraints.Min = image.Point{}
					ld := u.text(tsCallout, colOnAccent, ini).Layout(lg)
					c := m.Stop()
					off := op.Offset(image.Pt((d-ld.Size.X)/2, (d-ld.Size.Y)/2)).Push(gtx.Ops)
					c.Add(gtx.Ops)
					off.Pop()
					return layout.Dimensions{Size: image.Pt(d, d)}
				}),
				layout.Rigid(layout.Spacer{Width: gap2}.Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					label := email
					if label == "" {
						label = "Account"
					}
					return vcenter(gtx, u.text(tsCaption, colText, label).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.icon(gtx, icDropDown, 14, colTextSecondary, false)
				}),
			)
		})
		u.focusRing(gtx, &s.account, size, 8)
		return layout.Dimensions{Size: size}
	})
}

// initial is an email's first letter, upper-cased ("?" when there is none).
func initial(email string) string {
	for _, r := range email {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return strings.ToUpper(string(r))
		}
	}
	return "?"
}

// sidebarResize lets the sidebar's right edge be dragged (200–320 dp).
func (u *UI) sidebarResize(gtx layout.Context, size image.Point) {
	s := &u.side
	for {
		e, ok := s.drag.Update(gtx.Metric, gtx.Source, gesture.Horizontal)
		if !ok {
			break
		}
		switch e.Kind {
		case pointer.Press:
			s.dragFrom, s.dragW = e.Position.X, int(u.sidebarW())
		case pointer.Drag:
			dx := (e.Position.X - s.dragFrom) / gtx.Metric.PxPerDp
			w := min(max(s.dragW+int(dx), sidebarMinW), sidebarMaxW)
			if w != u.d.Settings.SidebarW {
				u.d.Settings.SidebarW = w
				u.redraw()
			}
		case pointer.Release, pointer.Cancel:
			u.saveSettings()
		}
	}
	hw := gtx.Dp(6)
	defer clip.Rect(image.Rect(size.X-hw, gtx.Dp(16), size.X+hw/2, size.Y-gtx.Dp(16))).Push(gtx.Ops).Pop()
	pointer.CursorColResize.Add(gtx.Ops)
	s.drag.Add(gtx.Ops)
}

// sidebarLayer draws the docked sidebar, or the sliding one over the
// content, and reports how much room it takes at the left.
func (u *UI) sidebarLayer(gtx layout.Context, docked bool) {
	s := &u.side
	sw := gtx.Dp(u.sidebarW())
	in := gtx.Dp(sidebarInset)
	size := image.Pt(sw, gtx.Constraints.Max.Y-2*in)
	if d := s.dockV; docked || d > 0 && !s.overlayOpen {
		// Docked, or sliding in or out with the content (inert going out).
		u.sidebarAt = image.Pt(in-int(float32(sw+2*in)*(1-d)+0.5), in)
		off := op.Offset(u.sidebarAt).Push(gtx.Ops)
		if docked {
			u.layoutSidebar(gtx, size)
		} else {
			pp := pointer.PassOp{}.Push(gtx.Ops)
			u.layoutSidebar(gtx.Disabled(), size)
			pp.Pop()
		}
		off.Pop()
		return
	}
	s.show.set(s.overlayOpen, gtx.Now)
	v := s.show.value(gtx, 240*time.Millisecond, u.reduceMotion())
	if v <= 0 {
		u.navRects = u.navRects[:0]
		return
	}
	if s.scrim.tapped(gtx) {
		u.closeSidebarOverlay()
	}
	g := gtx
	if !s.overlayOpen {
		g = gtx.Disabled()
	}
	paint.FillShape(g.Ops, colorAlpha(colScrim, uint8(float32(colScrim.A)*v*0.5)), clip.Rect{Max: g.Constraints.Max}.Op())
	if s.overlayOpen {
		s.scrim.layout(g, g.Constraints.Max)
	}
	u.sidebarAt = image.Pt(in-int(float32(sw+2*in)*(1-v)), in)
	off := op.Offset(u.sidebarAt).Push(g.Ops)
	opa := paint.PushOpacity(g.Ops, max(v, 0.01))
	if !s.overlayOpen {
		pp := pointer.PassOp{}.Push(g.Ops)
		u.layoutSidebar(g, size)
		pp.Pop()
	} else {
		u.layoutSidebar(g, size)
	}
	opa.Pop()
	off.Pop()
}

// setWindowFocused records whether the window has the focus: while it
// hasn't, selections use a neutral fill (as on macOS).
func (u *UI) setWindowFocused(f bool) {
	if u.unfocused != !f {
		u.unfocused = !f
		u.redraw()
	}
}

// windowConfigFocus takes the window's focus from the system. Unfocused
// counts only once the system has reported focus at all: a platform that
// never reports it keeps the accent.
func (u *UI) windowConfigFocus(focused bool) {
	if focused {
		u.sawFocus = true
	}
	if u.sawFocus {
		u.setWindowFocused(focused)
	}
}

// badgeState is a count pill's motion: it pops (springs down from 1.25)
// when the count rises, except on the first look.
type badgeState struct {
	n    int
	seen bool
	pop  spring
}

// track takes this frame's count (call it every frame, even at 0).
func (b *badgeState) track(n int) {
	switch {
	case !b.seen:
		b.pop.snap(1)
	case n > b.n:
		b.pop.snap(1.25)
		b.pop.set(1)
	}
	b.seen, b.n = true, n
}
