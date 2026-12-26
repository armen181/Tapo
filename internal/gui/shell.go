package gui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
)

// Dest is a top-level destination of the app (spec "Shell and navigation").
type Dest int

const (
	DestLive Dest = iota
	DestEvents
	DestSettings
)

func (d Dest) String() string { return [...]string{"live", "events", "settings"}[d] }

var destLabels = [...]string{"Live", "Events", "Settings"}

// destOf is the destination a screen belongs to.
func destOf(s Screen) Dest {
	switch s {
	case ScreenEvents, ScreenEvent:
		return DestEvents
	case ScreenSettings:
		return DestSettings
	}
	return DestLive
}

// goDest opens a destination; Live returns to the remembered view.
func (u *UI) goDest(d Dest) {
	switch d {
	case DestEvents:
		u.ShowEvents()
	case DestSettings:
		u.ShowSettings()
	default:
		if u.d.Settings.LiveView == "grid" {
			u.ShowGrid()
		} else {
			u.ShowCameras()
		}
	}
}

// rememberLiveView saves which Live view (cameras or grid) is open, so
// Live returns to it.
func (u *UI) rememberLiveView(s Screen) {
	v := map[Screen]string{ScreenCameras: "cameras", ScreenGrid: "grid"}[s]
	if v != "" && u.d.Settings.LiveView != v {
		u.d.Settings.LiveView = v
		u.saveSettings()
	}
}

// ShowSettings shows the Settings screen.
func (u *UI) ShowSettings() { u.setScreen(ScreenSettings) }

// shellState holds the rail / bottom bar widgets.
type shellState struct {
	dest    [3]widget.Clickable
	account widget.Clickable
	railBg  bool // swallows clicks on the rail's empty parts
}

// isDetail reports screens that replace the bottom bar with a back button.
func isDetail(s Screen) bool { return s == ScreenCamera || s == ScreenEvent }

// layoutShell draws the rail (≥ 600 dp) or the bottom bar (compact, not on
// detail screens) around content.
func (u *UI) layoutShell(gtx layout.Context, content layout.Widget) layout.Dimensions {
	for i := range u.shell.dest {
		if u.shell.dest[i].Clicked(gtx) {
			u.goDest(Dest(i))
		}
	}
	if u.shell.account.Clicked(gtx) {
		u.openAccountMenu()
	}
	u.navRects = u.navRects[:0]
	u.bottomBarShown = false
	u.contentOrigin = image.Point{}
	size := gtx.Constraints.Max
	if widthClass(widthDp(gtx)) == WCompact {
		if isDetail(u.screen) {
			return content(gtx)
		}
		barH := max(gtx.Dp(64), gtx.Dp(6+32+4)+gtx.Sp(tsCaption.Line)+gtx.Dp(4))
		cg := gtx
		cg.Constraints = layout.Exact(image.Pt(size.X, size.Y-barH))
		content(cg)
		off := op.Offset(image.Pt(0, size.Y-barH)).Push(gtx.Ops)
		u.bottomBar(gtx, image.Pt(size.X, barH), size.Y-barH)
		off.Pop()
		u.bottomBarShown = true
		return layout.Dimensions{Size: size}
	}
	railW := gtx.Dp(80)
	u.contentOrigin = image.Pt(railW, 0)
	u.rail(gtx, image.Pt(railW, size.Y))
	off := op.Offset(image.Pt(railW, 0)).Push(gtx.Ops)
	cg := gtx
	cg.Constraints = layout.Exact(image.Pt(size.X-railW, size.Y))
	content(cg)
	off.Pop()
	return layout.Dimensions{Size: size}
}

var destIcons = [...]*Icon{icLive, icBell, icSettings}

func (u *UI) rail(gtx layout.Context, size image.Point) {
	paint.FillShape(gtx.Ops, colSidebar, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Min: image.Pt(size.X-gtx.Dp(1), 0), Max: size}.Op())
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.shell.railBg)
	area.Pop()
	// App mark.
	mark := op.Offset(image.Pt((size.X-gtx.Dp(32))/2, gtx.Dp(16))).Push(gtx.Ops)
	appMark(gtx, 32)
	mark.Pop()
	y := gtx.Dp(72)
	itemH := gtx.Dp(8+32+4) + gtx.Sp(tsCaption.Line) + gtx.Dp(6) // pill + label (grows with Text size)
	cur := destOf(u.screen)
	for i := range u.shell.dest {
		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(size.X, itemH))
		u.navItem(g, Dest(i), Dest(i) == cur, false)
		off.Pop()
		u.navRects = append(u.navRects, image.Rect(0, y, size.X, y+itemH))
		y += itemH + gtx.Dp(4)
	}
	// Account at the bottom.
	ab := gtx.Dp(40)
	off := op.Offset(image.Pt((size.X-ab)/2, size.Y-ab-gtx.Dp(16))).Push(gtx.Ops)
	d := u.iconBtn(gtx, &u.shell.account, icAccount, "Account", IconOpts{Side: TipRight, Color: colTextSecondary})
	u.menuAnchor(gtx, &u.shell.account, d.Size)
	off.Pop()
}

func (u *UI) bottomBar(gtx layout.Context, size image.Point, top int) {
	paint.FillShape(gtx.Ops, colSidebar, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Max: image.Pt(size.X, gtx.Dp(1))}.Op())
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &u.shell.railBg)
	area.Pop()
	w := size.X / len(u.shell.dest)
	cur := destOf(u.screen)
	for i := range u.shell.dest {
		off := op.Offset(image.Pt(i*w, 0)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(w, size.Y))
		u.navItem(g, Dest(i), Dest(i) == cur, true)
		off.Pop()
		u.navRects = append(u.navRects, image.Rect(i*w, top, (i+1)*w, top+size.Y))
	}
}

// navItem is one destination: a pill with the icon, and the label below.
func (u *UI) navItem(gtx layout.Context, d Dest, selected, bar bool) layout.Dimensions {
	b := &u.shell.dest[d]
	return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		semantic.Button.Add(gtx.Ops)
		semantic.LabelOp(destLabels[d]).Add(gtx.Ops)
		semantic.SelectedOp(selected).Add(gtx.Ops)
		size := gtx.Constraints.Max
		pw, ph := gtx.Dp(56), gtx.Dp(32)
		top := gtx.Dp(8)
		if bar {
			top = gtx.Dp(6)
		}
		pill := image.Rect((size.X-pw)/2, top, (size.X+pw)/2, top+ph)
		fg, lc := colTextSecondary, colTextSecondary
		switch {
		case selected:
			paint.FillShape(gtx.Ops, colorAlpha(colAccent, 0x33), clip.UniformRRect(pill, ph/2).Op(gtx.Ops))
			fg, lc = colAccentText, colText
		case b.Hovered():
			paint.FillShape(gtx.Ops, colControl, clip.UniformRRect(pill, ph/2).Op(gtx.Ops))
			fg, lc = colText, colText
		}
		is := gtx.Dp(24)
		io := op.Offset(image.Pt((size.X-is)/2, top+(ph-is)/2)).Push(gtx.Ops)
		ig := gtx
		ig.Constraints = layout.Exact(image.Pt(is, is))
		n := 0
		if d == DestEvents {
			n = u.newEvents
		}
		u.badge(ig, n, func(gtx layout.Context) layout.Dimensions { return destIcons[d].Layout(gtx, fg) })
		io.Pop()
		lo := op.Offset(image.Pt(0, top+ph+gtx.Dp(4))).Push(gtx.Ops)
		lg := gtx
		lg.Constraints = layout.Constraints{Min: image.Pt(size.X, 0), Max: image.Pt(size.X, gtx.Sp(tsCaption.Line))}
		l := u.text(tsCaption, lc, destLabels[d])
		l.Alignment = text.Middle
		if selected {
			l.Font.Weight = tsCallout.Weight
		}
		l.Layout(lg)
		lo.Pop()
		u.focusRing(gtx, b, size, rButton)
		return layout.Dimensions{Size: size}
	})
}

// openAccountMenu opens the account menu: the email, and Sign out.
func (u *UI) openAccountMenu() {
	email := u.d.Account.Status().Email
	if email == "" {
		email = "Signed in"
	}
	u.openMenu(&u.shell.account, []MenuItem{{Label: email, Icon: icAccount, Disabled: true}, {Label: "Sign out", Icon: icLogout}}, func(i int) {
		if i == 1 {
			u.SignOut()
		}
	}, TipAbove)
}

// shortcut is one keyboard shortcut, for the sheet and Settings.
type shortcut struct{ Keys, What, Where string }

var shortcuts = []shortcut{
	{"Ctrl+1", "Live", "Everywhere"},
	{"Ctrl+2", "Events", "Everywhere"},
	{"Ctrl+3", "Settings", "Everywhere"},
	{"Esc", "Close or go back", "Everywhere"},
	{"? or F1", "This list", "Everywhere"},
	{"Tab / Shift+Tab", "Move between controls", "Everywhere"},
	{"Enter or Space", "Press the focused control", "Everywhere"},
	{"Arrow keys", "Move between camera tiles", "Live"},
	{"Ctrl+arrow", "Swap the focused grid cell", "Grid"},
	{"Arrow keys", "Pan and tilt (hold)", "Camera"},
	{"1 … 9", "Go to a saved position", "Camera"},
	{"F", "Fullscreen", "Camera"},
	{"M", "Listen on/off", "Camera"},
	{"S", "Snapshot", "Camera"},
	{"Q", "HD / SD", "Camera"},
	{"I", "Show or hide the panel", "Camera"},
	{"[ and ]", "Previous / next camera", "Camera"},
	{"Up / Down", "Previous / next event", "Events"},
	{"Space", "Play / pause", "Event clip"},
	{"← / →", "Back / forward 5 seconds", "Event clip"},
}

// openShortcuts shows the keyboard shortcut sheet.
func (u *UI) openShortcuts() {
	u.openDialog(Dialog{Title: "Keyboard shortcuts", Confirm: "Close", NoCancel: true, Body: u.shortcutList, Width: 560, NoIcon: true})
}

func (u *UI) shortcutList(gtx layout.Context) layout.Dimensions {
	u.dlg.list.Axis = layout.Vertical
	return u.dlg.list.Layout(gtx, len(shortcuts), func(gtx layout.Context, i int) layout.Dimensions {
		s := shortcuts[i]
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(132)
					gtx.Constraints.Max.X = gtx.Dp(132)
					return u.text(tsCallout, colAccentText, s.Keys).Layout(gtx)
				}),
				layout.Flexed(1, u.text(tsBody, colText, s.What).Layout),
				layout.Rigid(u.text(tsCaption, colTextSecondary, s.Where).Layout),
			)
		})
	})
}

// windowTitle is the window's title on a screen.
func windowTitle(s Screen, camera string) string {
	switch s {
	case ScreenCamera:
		if camera != "" {
			return camera + " — Tapo Viewer"
		}
	case ScreenEvents, ScreenEvent:
		return "Events — Tapo Viewer"
	case ScreenSettings:
		return "Settings — Tapo Viewer"
	}
	return "Tapo Viewer"
}

// updateTitle sets the window title when it changes.
func (u *UI) updateTitle() {
	name := ""
	if d, ok := u.device(u.cameraID); ok && u.screen == ScreenCamera {
		name = d.Name()
	}
	t := windowTitle(u.screen, name)
	if t == u.title {
		return
	}
	u.title = t
	if u.d.SetTitle != nil {
		u.d.SetTitle(t)
	}
}

// singleKeysOn reports whether single-key shortcuts may act now: not
// turned off, nothing typed into, no dialog or menu open.
func (u *UI) singleKeysOn() bool {
	return !u.d.Settings.NoSingleKeys && !u.typing && !u.modal() && !u.menu.open()
}

// shellKeys are the shortcuts that work on every signed-in screen.
func (u *UI) shellKeys(gtx layout.Context) {
	signedIn := u.screen != ScreenStarting && u.screen != ScreenSignIn && u.screen != ScreenNoFFmpeg && u.screen != ScreenOffline
	for {
		ev, ok := gtx.Event(
			key.Filter{Name: "1", Required: key.ModShortcut},
			key.Filter{Name: "2", Required: key.ModShortcut},
			key.Filter{Name: "3", Required: key.ModShortcut},
			key.Filter{Name: "?", Optional: key.ModShift},
			key.Filter{Name: "/", Required: key.ModShift},
			key.Filter{Name: key.NameF1},
		)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || !signedIn {
			continue
		}
		switch e.Name {
		case "1", "2", "3":
			if u.modal() {
				continue
			}
			u.closeMenu()
			u.goDest(Dest(e.Name[0] - '1'))
		case "?", "/":
			if u.singleKeysOn() {
				u.openShortcuts()
			}
		case key.NameF1:
			if !u.modal() {
				u.openShortcuts()
			}
		}
	}
}
