package gui

import (
	"image"
	"runtime"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
)

// Dest is a top-level destination of the app (spec "Shell and navigation").
type Dest int

const (
	DestLive Dest = iota
	DestEvents
	DestSettings // Preferences (a panel, not a screen)
)

func (d Dest) String() string { return [...]string{"live", "events", "settings"}[d] }

var destLabels = [...]string{"Live", "Events", "Settings"}

// destOf is the destination a screen belongs to.
func destOf(s Screen) Dest {
	switch s {
	case ScreenEvents, ScreenEvent:
		return DestEvents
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
func (u *UI) ShowSettings() { u.openPrefs(prefsGeneral) }

// isDetail reports screens shown in place of a destination (Back returns).
func isDetail(s Screen) bool { return s == ScreenCamera || s == ScreenEvent }

// layoutShell draws the sidebar (docked beside the content, or sliding over
// it) and the content with the current screen transition.
func (u *UI) layoutShell(gtx layout.Context, content layout.Widget) layout.Dimensions {
	u.sidebarClicks(gtx)
	size := gtx.Constraints.Max
	docked := u.sidebarDocked()
	if docked {
		u.side.overlayOpen = false
	}
	// Docking or hiding the sidebar with its button or Ctrl+\ springs the
	// sidebar and the content; a resize or a screen change snaps.
	s := &u.side
	target := float32(0)
	if docked {
		target = 1
	}
	switch {
	case !s.dockInit:
		s.dock.snap(target)
		s.dockInit = true
	case docked != s.dockWas && s.dockAnim:
		s.dock.set(target)
	case docked != s.dockWas || s.dock.moving() && s.dock.target() != target:
		s.dock.snap(target)
	}
	s.dockWas, s.dockAnim = docked, false
	s.dockV = min(max(s.dock.value(gtx, springSmooth, u.reduceMotion()), 0), 1)
	full := gtx.Dp(u.sidebarW()) + 2*gtx.Dp(sidebarInset)
	u.contentOrigin = image.Pt(int(float32(full)*s.dockV+0.5), 0)
	cg := gtx
	cg.Constraints = layout.Exact(image.Pt(size.X-u.contentOrigin.X, size.Y))
	off := op.Offset(u.contentOrigin).Push(gtx.Ops)
	u.withTransition(cg, content)
	off.Pop()
	u.navRects = u.navRects[:0]
	u.sidebarLayer(gtx, docked)
	return layout.Dimensions{Size: size}
}

// Screen transitions (spec "Stage 7b: Motion"): destinations fade in and
// rise 8 dp; detail screens slide in 24 dp from the right; Back from the
// left.
const (
	transRise = iota
	transPush
	transPop
)

type transition struct {
	kind    int
	f       fade
	pending bool
}

// startTransition begins the transition into screen s from old.
func (u *UI) startTransition(old, s Screen) {
	k := transRise
	switch {
	case isDetail(s) && !isDetail(old):
		k = transPush
	case isDetail(old) && !isDetail(s):
		k = transPop
	}
	u.trans = transition{kind: k, pending: true}
}

// withTransition draws content faded and offset by the running transition.
func (u *UI) withTransition(gtx layout.Context, content layout.Widget) {
	t := &u.trans
	if t.pending {
		t.pending = false
		t.f = fade{}
		t.f.set(true, gtx.Now)
	}
	v := float32(1)
	if !t.f.at.IsZero() {
		v = t.f.value(gtx, 220*time.Millisecond, u.reduceMotion())
	}
	off := image.Point{}
	switch t.kind {
	case transRise:
		off.Y = int((1 - v) * float32(gtx.Dp(8)))
	case transPush:
		off.X = int((1 - v) * float32(gtx.Dp(24)))
	case transPop:
		off.X = -int((1 - v) * float32(gtx.Dp(24)))
	}
	u.transOffset = off
	if v >= 1 {
		content(gtx)
		return
	}
	st := op.Offset(off).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, v)
	content(gtx)
	opa.Pop()
	st.Pop()
}

// openAccountMenu opens the account menu: the email, Preferences,
// Keyboard shortcuts and Sign out.
func (u *UI) openAccountMenu() {
	email := u.d.Account.Status().Email
	if email == "" {
		email = "Signed in"
	}
	u.openMenu(&u.side.account, []MenuItem{
		{Label: email, Icon: icAccount, Disabled: true},
		{Separator: true},
		{Label: "Preferences…", Icon: icSettings, Shortcut: shortcutKey(",")},
		{Label: "Keyboard shortcuts", Icon: icKeyboard, Shortcut: "?"},
		{Separator: true},
		{Label: "Sign out", Icon: icLogout},
	}, func(i int) {
		switch i {
		case 2:
			u.ShowSettings()
		case 3:
			u.openShortcuts()
		case 5:
			u.SignOut()
		}
	}, TipAbove)
}

// shortcutKey names a Ctrl (Cmd on macOS) shortcut.
func shortcutKey(k string) string {
	if runtime.GOOS == "darwin" {
		return "⌘" + k
	}
	return "Ctrl+" + k
}

// shortcut is one keyboard shortcut, for the sheet and Settings.
type shortcut struct{ Keys, What, Where string }

var shortcuts = []shortcut{
	{shortcutKey("1"), "Live", "Everywhere"},
	{shortcutKey("2"), "Events", "Everywhere"},
	{shortcutKey("3") + " or " + shortcutKey(","), "Preferences", "Everywhere"},
	{shortcutKey("\\"), "Show or hide the sidebar", "Everywhere"},
	{shortcutKey("K"), "Quick switcher: go to a camera or a place", "Everywhere"},
	{shortcutKey("F"), "Search cameras", "Live"},
	{"Shift+F10", "The menu of the focused camera, cell or event", "Everywhere"},
	{"Esc", "Close or go back", "Everywhere"},
	{"? or F1", "This list", "Everywhere"},
	{"Tab / Shift+Tab", "Move between controls", "Everywhere"},
	{"Enter or Space", "Press the focused control", "Everywhere"},
	{"Arrow keys", "Move between camera tiles", "Live"},
	{shortcutKey("arrow"), "Swap the focused grid cell", "Grid"},
	{"Arrow keys", "Pan and tilt (hold)", "Camera"},
	{"1 … 9", "Go to a saved position", "Camera"},
	{"F", "Fullscreen", "Camera"},
	{"M", "Listen on/off", "Camera"},
	{"S", "Snapshot", "Camera"},
	{"Q", "HD / SD", "Camera"},
	{"I", "Show or hide the inspector", "Camera"},
	{"P", "Show or hide the pan & tilt pad", "Camera"},
	{"[ and ]", "Previous / next camera", "Camera"},
	{"+ / - / 0", "Zoom in / out / whole picture (or scroll)", "Camera"},
	{"Up / Down, J / K", "Newer / older event", "Events"},
	{"Space", "Play / pause", "Event clip"},
	{"F or double-click", "Clip fullscreen", "Event clip"},
	{"← / →", "Back / forward 5 seconds", "Event clip"},
}

// openShortcuts shows the keyboard shortcut sheet.
func (u *UI) openShortcuts() {
	u.openDialog(Dialog{Title: "Keyboard shortcuts", Confirm: "Close", NoCancel: true, Body: u.shortcutList, Width: 560, NoIcon: true})
}

func (u *UI) shortcutList(gtx layout.Context) layout.Dimensions {
	d := u.scrollList(gtx, &u.dlg.list, len(shortcuts), func(gtx layout.Context, i int) layout.Dimensions {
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
	u.bottomFade(gtx, &u.dlg.list, len(shortcuts), d.Size, colElevated)
	return d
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
			key.Filter{Name: ",", Required: key.ModShortcut},
			key.Filter{Name: "F", Required: key.ModShortcut},
			key.Filter{Name: `\`, Required: key.ModShortcut},
			key.Filter{Name: "K", Required: key.ModShortcut},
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
		case "F":
			if !u.modal() {
				u.closeMenu()
				u.findCamera()
			}
		case ",":
			if !u.modal() {
				u.closeMenu()
				u.ShowSettings()
			}
		case `\`:
			if !u.modal() {
				u.toggleSidebar()
			}
		case "K":
			if u.switcher.open {
				u.closeSwitcher()
			} else if !u.modal() {
				u.openSwitcher()
			}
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
