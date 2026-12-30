package gui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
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

// settingsView holds the Preferences controls.
type settingsView struct {
	lookGen            int // bumped on entering Settings: only the newest lookups apply
	signOut, test      widget.Clickable
	alerts             map[string]*widget.Clickable
	quality            Segmented
	textSize           Segmented
	textSizePop        widget.Clickable // the pop-up when the segments don't fit
	notify             bool             // the system has a notification tool (looked up on entering)
	keep, motion, keys widget.Clickable
	vol                widget.Float
	volDragging        bool
	ffmpeg             string // where FFmpeg was found (looked up on entering)
}

func (s *settingsView) alertBtn(id string) *widget.Clickable { return lazy(&s.alerts, id) }

// lookupSystem finds out, in the background, whether the system can show
// notifications and where FFmpeg is (shown in Preferences).
func (u *UI) lookupSystem() {
	{
		u.set.notify = true
		u.set.lookGen++ // an older lookup still running must not win
		gen := u.set.lookGen
		if f := u.d.CanNotify; f != nil {
			u.run(func() func() {
				ok := f()
				return func() {
					if gen == u.set.lookGen {
						u.set.notify = ok
					}
				}
			})
		}
		if f := u.d.FFmpegPath; f != nil {
			u.run(func() func() {
				p := f()
				return func() {
					if gen == u.set.lookGen {
						u.set.ffmpeg = p
					}
				}
			})
		}
	}
}

// sendTestNotification shows a test desktop notification.
func (u *UI) sendTestNotification() {
	notify := u.d.Notify
	if notify == nil {
		u.toastErr("Desktop notifications aren't available")
		return
	}
	u.run(func() func() {
		err := notify("Tapo Viewer", "Desktop alerts are working.", nil)
		return func() {
			if err != nil {
				u.toastErr("Couldn't show a notification: " + friendly(err))
				return
			}
			u.toastFor("Test notification sent", 3*time.Second)
		}
	})
}

// pickTextScale sets the Text size (an index into textScales).
func (u *UI) pickTextScale(i int) {
	if i < 0 || i >= len(textScales) {
		return
	}
	s := textScales[i]
	if s == 1 {
		s = 0
	}
	u.d.Settings.TextScale = s
	u.saveSettings()
	u.redraw()
}

// pickDefaultQuality sets the quality of cameras opened the first time
// (0 HD, 1 SD).
func (u *UI) pickDefaultQuality(i int) {
	u.d.Settings.DefQuality = map[int]string{0: "", 1: "VGA"}[i]
	u.saveSettings()
	u.redraw()
}

func (u *UI) canNotify() bool { return u.set.notify }

// Preferences (spec "Stage 7b: Screens — Preferences"): a floating panel
// over the app with six tabs.
const (
	prefsGeneral = iota
	prefsAppearance
	prefsVideo
	prefsNotifications
	prefsAccount
	prefsAbout
	prefsTabs
)

var prefsTabNames = [prefsTabs]string{"General", "Appearance", "Video", "Notifications", "Account", "About"}
var prefsTabIcons = [prefsTabs]*Icon{icSettings, icAppearance, icCamera, icBell, icAccount, icInfo}

type prefsState struct {
	open     bool
	tab      int
	tabs     [prefsTabs]widget.Clickable
	close    widget.Clickable
	scrim    tapArea
	panel    bool // the panel swallows the pointer
	f        fade
	sc       spring
	hlX      spring // the selected tab's capsule: which tab it is on (2.5: between two)
	list     widget.List
	rect     image.Rectangle // the panel, in the window, last frame (tests)
	looks    [3]widget.Clickable
	swatches [10]widget.Clickable // System, then the nine accents
	liveView Segmented
	transp   widget.Clickable
	keysList widget.Clickable // Show keyboard shortcuts
	opener   event.Tag        // had the keyboard focus when Preferences opened
	v        float32          // the panel's opacity last frame (tests)
	tabV     float32          // the tab's fade-in last frame (tests)
	closing  bool             // closed, still fading out (inert)
	tabF     fade             // the body fading in after a tab change
	lastTab  int
	h        spring // the panel's height (fits the tab's content)
	hSnap    bool   // set the height without animating (just opened)
}

// openPrefs opens Preferences at a tab.
func (u *UI) openPrefs(tab int) {
	if tab < 0 || tab >= prefsTabs {
		tab = prefsGeneral
	}
	p := &u.prefs
	if !p.open {
		if !p.closing { // a fresh open (reopening mid-close reverses instead)
			p.opener = nil
			if u.kbd {
				p.opener = u.lastFocused
			}
			p.f = fade{}
			p.sc.snap(0.96)
			p.hSnap, p.lastTab = true, tab
			p.list.Position = layout.Position{} // at its top, measured afresh
		}
		u.lookupSystem()
		p.sc.set(1)
		p.open, p.closing = true, false
	}
	u.prefs.tab = tab
	u.closeMenu()
	u.redraw()
}

// closePrefs closes Preferences.
func (u *UI) closePrefs() bool {
	if !u.prefs.open {
		return false
	}
	u.prefs.open, u.prefs.closing = false, true
	u.prefs.sc.set(0.96)
	if u.prefs.opener != nil {
		u.refocus = u.prefs.opener
	}
	u.redraw()
	return true
}

// layoutPrefs draws the Preferences panel (over a scrim) while it is open.
func (u *UI) layoutPrefs(gtx layout.Context) {
	p := &u.prefs
	if !p.open && !p.closing {
		p.f, p.rect, p.v = fade{}, image.Rectangle{}, 0
		return
	}
	if p.open {
		if p.close.Clicked(gtx) || p.scrim.tapped(gtx) {
			u.closePrefs()
		}
		for i := range p.tabs {
			if p.tabs[i].Clicked(gtx) {
				p.tab = i
			}
		}
		if k := u.choiceKeys(gtx, p.tabs[:]); k >= 0 {
			p.tab = k
		}
	}
	if p.open && !p.f.on {
		p.f.set(true, gtx.Now)
	}
	if p.closing && p.f.on {
		p.f.set(false, gtx.Now)
	}
	reduce := u.reduceMotion()
	v := p.f.value(gtx, 180*time.Millisecond, reduce)
	if p.closing && v <= 0 {
		p.closing, p.rect, p.v = false, image.Rectangle{}, 0
		return
	}
	p.v = v
	if p.tab != p.lastTab { // the new tab's content fades in
		p.lastTab = p.tab
		p.list.Position.First, p.list.Position.Offset = 0, 0
		p.tabF = fade{}
		p.tabF.set(true, gtx.Now)
	}
	p.tabV = p.tabF.value(gtx, 120*time.Millisecond, reduce)
	if p.tabF.at.IsZero() {
		p.tabV = 1
	}
	if p.closing { // drawn going away, but the screen below takes the input
		gtx = gtx.Disabled()
		defer pointer.PassOp{}.Push(gtx.Ops).Pop()
	}
	scale := p.sc.value(gtx, springSmooth, reduce)
	win := gtx.Constraints.Max
	full := widthDp(gtx) < 720
	paint.FillShape(gtx.Ops, color.NRGBA{A: uint8(255 * pick[float32](curPalette.Dark, 0.35, 0.2) * v)}, clip.Rect{Max: win}.Op())
	if p.open {
		p.scrim.layout(gtx, win)
	}
	// The height fits the tab's content (measured last frame), within limits.
	maxH := min(gtx.Dp(600), win.Y-gtx.Dp(48))
	want := maxH
	if n := p.list.Position.Length; n > 0 {
		want = min(max(prefsTabH(gtx)+hairline(gtx)+n, gtx.Dp(320)), maxH)
	}
	if p.hSnap || !p.h.init {
		p.h.snap(float32(want))
		p.hSnap = p.list.Position.Length == 0 // until the content is measured
	} else {
		p.h.set(float32(want))
	}
	h := min(int(p.h.value(gtx, springSmooth, reduce)+0.5), maxH)
	size := image.Pt(min(gtx.Dp(680), win.X-gtx.Dp(48)), h)
	r := gtx.Dp(rPanel)
	if full {
		size, r = win, 0
	}
	at := image.Pt((win.X-size.X)/2, (win.Y-size.Y)/2)
	p.rect = image.Rectangle{Min: at, Max: at.Add(size)}
	off := op.Offset(at).Push(gtx.Ops)
	tr := op.Affine(f32.AffineId().Scale(f32.Pt(float32(size.X)/2, float32(size.Y)/2), f32.Pt(scale, scale))).Push(gtx.Ops)
	opa := paint.PushOpacity(gtx.Ops, v)
	if !full {
		u.shadow(gtx, size, rPanel, u.shadowLg())
	}
	u.glassA(gtx, size, unitPx(gtx, r), colElevated, 1)
	cl := clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops)
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.panel)
	area.Pop()
	g := gtx
	g.Constraints = layout.Exact(size)
	layout.Flex{Axis: layout.Vertical}.Layout(g,
		layout.Rigid(u.prefsTabBar),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			paint.FillShape(gtx.Ops, colSeparator, clip.Rect{Max: image.Pt(gtx.Constraints.Max.X, hairline(gtx))}.Op())
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, hairline(gtx))}
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			defer paint.PushOpacity(gtx.Ops, p.tabV).Pop()
			return u.prefsBody(gtx)
		}),
	)
	cl.Pop()
	opa.Pop()
	tr.Pop()
	off.Pop()
}

// prefsTabH is the tab bar's height: 64 dp, more for large text.
func prefsTabH(gtx layout.Context) int {
	return max(gtx.Dp(64), gtx.Dp(22+3+23)+gtx.Sp(tsCaption.Line))
}

// prefsTabSpans is where each tab starts, and where the last one ends, in a
// bar w wide: equal tabs in the middle, clear of the close button, or as
// wide as their labels when large text needs it (and it fits).
func (u *UI) prefsTabSpans(gtx layout.Context, w int) [prefsTabs + 1]int {
	room := w - gtx.Dp(52)
	even := min(gtx.Dp(88), room/prefsTabs)
	var ws [prefsTabs]int
	sum, wide := 0, false
	for i := range ws {
		m := op.Record(gtx.Ops)
		g := gtx.Disabled()
		g.Constraints = layout.Constraints{Max: image.Pt(1<<16, 1<<16)}
		ws[i] = u.text(tsCaption, colText, prefsTabNames[i]).Layout(g).Size.X + gtx.Dp(14)
		m.Stop()
		sum += ws[i]
		wide = wide || ws[i] > even
	}
	if !wide || sum > room {
		for i := range ws {
			ws[i] = even
		}
		sum = even * prefsTabs
	}
	var xs [prefsTabs + 1]int
	xs[0] = max(min((w-sum)/2, room-sum), 0)
	for i, tw := range ws {
		xs[i+1] = xs[i] + tw
	}
	return xs
}

// prefsTabBar is the row of icon-and-label tabs, with a sliding capsule
// behind the selected one, and the close button.
func (u *UI) prefsTabBar(gtx layout.Context) layout.Dimensions {
	p := &u.prefs
	w := gtx.Constraints.Max.X
	h := prefsTabH(gtx)
	xs := u.prefsTabSpans(gtx, w)
	// The capsule slides from tab to tab, and stays on its tab when the
	// window's width moves the tabs.
	p.hlX.set(float32(p.tab))
	on := min(max(p.hlX.value(gtx, springSmooth, u.reduceMotion()), 0), prefsTabs-1)
	from := min(int(on), prefsTabs-2)
	between := func(a, b int) int { return a + int(float32(b-a)*(on-float32(from))+0.5) }
	hl := image.Rect(between(xs[from], xs[from+1])+gtx.Dp(4), gtx.Dp(8), between(xs[from+1], xs[from+2])-gtx.Dp(4), h-gtx.Dp(6))
	paint.FillShape(gtx.Ops, colControl, clip.UniformRRect(hl, gtx.Dp(10)).Op(gtx.Ops))
	for i := 0; i < prefsTabs; i++ {
		b := &p.tabs[i]
		sel := i == p.tab
		layoutAt(gtx, image.Pt(xs[i], 0), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(xs[i+1]-xs[i], h))
			return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.RadioButton.Add(gtx.Ops)
				semantic.LabelOp(prefsTabNames[i]).Add(gtx.Ops)
				semantic.SelectedOp(sel).Add(gtx.Ops)
				fg := colTextSecondary
				if sel || b.Hovered() {
					fg = colText
				}
				ic := fg
				if sel {
					ic = colAccentText
				}
				layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.icon(gtx, prefsTabIcons[i], 22, ic, sel) }),
						layout.Rigid(layout.Spacer{Height: 3}.Layout),
						layout.Rigid(u.text(tsCaption, fg, prefsTabNames[i]).Layout),
					)
				})
				u.focusRing(gtx, b, gtx.Constraints.Max, 10)
				return layout.Dimensions{Size: gtx.Constraints.Max}
			})
		})
	}
	layoutAt(gtx, image.Pt(w-gtx.Dp(44), gtx.Dp(16)), func(gtx layout.Context) layout.Dimensions {
		return u.iconBtn(gtx, &p.close, icClose, "Close (Esc)", IconOpts{Side: TipLeft})
	})
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// prefsBody is the selected tab: titled groups of rows.
func (u *UI) prefsBody(gtx layout.Context) layout.Dimensions {
	p := &u.prefs
	s := &u.set
	st := u.d.Settings
	cams := u.d.Account.Cameras()
	// The controls' clicks, whichever tab shows them.
	if s.signOut.Clicked(gtx) {
		u.closePrefs()
		u.SignOut()
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	if s.test.Clicked(gtx) {
		u.sendTestNotification()
	}
	for _, d := range cams {
		if s.alertBtn(d.DeviceID).Clicked(gtx) {
			st.SetAlert(d.DeviceID, !st.AlertOn(d.DeviceID))
			u.saveSettings()
		}
	}
	for b, f := range map[*widget.Clickable]*bool{&s.keep: &st.KeepControls, &s.motion: &st.ReduceMotion, &p.transp: &st.ReduceTransparency} {
		if b.Clicked(gtx) {
			*f = !*f
			u.saveSettings()
		}
	}
	if s.keys.Clicked(gtx) {
		st.NoSingleKeys = !st.NoSingleKeys
		u.saveSettings()
	}
	if p.keysList.Clicked(gtx) {
		u.openShortcuts()
	}
	for i, look := range []string{"", "light", "dark"} {
		if p.looks[i].Clicked(gtx) && st.Appearance != look {
			st.Appearance = look
			u.saveSettings()
		}
	}
	for i := range p.swatches {
		if p.swatches[i].Clicked(gtx) {
			id := ""
			if i > 0 {
				id = accents[i-1].ID
			}
			if st.Accent != id {
				st.Accent = id
				u.saveSettings()
			}
		}
	}

	type section struct {
		title string
		rows  []layout.Widget
		note  string
	}
	sw := func(b *widget.Clickable, title, desc string, on bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.switchRow(gtx, b, title, desc, on) }
	}
	row := func(label, desc string, w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.formRow(gtx, label, desc, w) }
	}
	value := func(label, v string) layout.Widget {
		return row(label, "", func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
			l := u.text(tsBody, colTextSecondary, v)
			l.MaxLines = 2
			return l.Layout(gtx)
		})
	}
	var secs []section
	switch p.tab {
	case prefsGeneral:
		sel := 0
		if st.LiveView == "grid" {
			sel = 1
		}
		secs = append(secs, section{title: "Live", rows: []layout.Widget{
			row("Default live view", "What Live opens", func(gtx layout.Context) layout.Dimensions {
				d, k := u.segmented(gtx, &p.liveView, []string{"Cameras", "Grid"}, []*Icon{icList, icGrid}, sel)
				if k >= 0 {
					st.LiveView = []string{"cameras", "grid"}[k]
					u.saveSettings()
				}
				return d
			}),
			sw(&s.keep, "Keep video controls visible", "The controls over the video don't hide", st.KeepControls),
		}})
		secs = append(secs, section{title: "Keyboard", rows: []layout.Widget{
			sw(&s.keys, "Single-key shortcuts", "Keys like F, M and S in the camera view. Turn off if they get in the way.", !st.NoSingleKeys),
			row("Keyboard shortcuts", "", func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &p.keysList, "Show all", BtnOpts{Variant: Secondary, Small: true, Icon: icKeyboard})
			}),
		}})
	case prefsAppearance:
		secs = append(secs, section{title: "Appearance", rows: []layout.Widget{u.appearanceRow}})
		secs = append(secs, section{title: "Accent colour", rows: []layout.Widget{u.accentRow}})
		secs = append(secs, section{title: "Accessibility", rows: []layout.Widget{
			row("Text size", "", func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(360))
				return u.textSizeChoice(gtx)
			}),
			sw(&s.motion, "Reduce motion", "No slides, fades or bounces", st.ReduceMotion),
			sw(&p.transp, "Reduce transparency", "Solid panels; no blur over video", st.ReduceTransparency),
		}})
	case prefsVideo:
		secs = append(secs, section{title: "Video", rows: []layout.Widget{
			row("Quality for new cameras", "", func(gtx layout.Context) layout.Dimensions {
				sel := 0
				if st.DefQuality == "VGA" {
					sel = 1
				}
				d, k := u.segmented(gtx, &s.quality, []string{"HD", "SD"}, nil, sel)
				if k >= 0 {
					u.pickDefaultQuality(k)
				}
				return d
			}),
			row("Listening volume", "", func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(200), gtx.Dp(32)))
				if !s.vol.Dragging() {
					s.vol.Value = float32(st.Volume())
				}
				d, changed := u.slider(gtx, &s.vol, "Listening volume")
				if changed {
					u.applyVolume(float64(s.vol.Value))
					if !s.vol.Dragging() {
						u.saveSettings()
					}
				}
				if s.volDragging && !s.vol.Dragging() {
					u.saveSettings()
				}
				s.volDragging = s.vol.Dragging()
				return d
			}),
		}})
		ff := s.ffmpeg
		if ff == "" {
			ff = "—"
		}
		secs = append(secs, section{title: "Decoder", rows: []layout.Widget{value("FFmpeg", ff)}})
	case prefsNotifications:
		var rows []layout.Widget
		for _, d := range cams {
			rows = append(rows, sw(s.alertBtn(d.DeviceID), d.Name(), "", st.AlertOn(d.DeviceID)))
		}
		note := "A desktop notification when a camera sees motion or a person. Alerts check every 30 seconds while the app is open."
		if !u.canNotify() {
			note = "This system has no notification tool, so desktop alerts can't be shown."
		}
		secs = append(secs, section{title: "Cameras", rows: rows, note: note})
		if u.canNotify() {
			secs = append(secs, section{title: "Test", rows: []layout.Widget{
				row("Send a test notification", "", func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &s.test, "Send", BtnOpts{Variant: Secondary, Small: true, Icon: icBell})
				}),
			}})
		}
	case prefsAccount:
		email := u.d.Account.Status().Email
		if email == "" {
			email = "Signed in"
		}
		secs = append(secs, section{title: "TP-Link account", rows: []layout.Widget{
			value("Email", email),
			row("Sign out", "This computer forgets your sign-in", func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &s.signOut, "Sign out", BtnOpts{Variant: Danger, Small: true, Icon: icLogout})
			}),
		}})
	case prefsAbout:
		version := u.d.Version
		if version == "" {
			version = "development build"
		}
		ff := s.ffmpeg
		if ff == "" {
			ff = "—"
		}
		settingsDir := "—"
		if st.path != "" {
			settingsDir = filepath.Dir(st.path)
		}
		secs = append(secs, section{rows: []layout.Widget{u.aboutHeader}})
		secs = append(secs, section{title: "Details", rows: []layout.Widget{
			value("Version", version), value("FFmpeg", ff), value("Settings", settingsDir), value("Snapshots", u.d.SnapshotDir),
		}})
	}
	var items []layout.Widget
	for _, sec := range secs {
		if sec.title != "" {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: gap5 + gap1, Top: gap4, Bottom: 6}.Layout(gtx, u.text(tsCallout, colTextSecondary, sec.title).Layout)
			})
		}
		if len(sec.rows) > 0 {
			top := unit.Dp(0)
			if sec.title == "" { // no header above it: keep it off the tab bar
				top = gap4
			}
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: gap5, Right: gap5, Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.groupFill(gtx, panelGroupFill(), sec.rows...)
				})
			})
		}
		if sec.note != "" {
			items = append(items, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: gap5 + gap1, Right: gap5, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsCaption, colTextSecondary, sec.note)
					l.MaxLines = 4
					return l.Layout(gtx)
				})
			})
		}
	}
	items = append(items, layout.Spacer{Height: gap5}.Layout)
	d := u.scrollList(gtx, &p.list, len(items), func(gtx layout.Context, i int) layout.Dimensions { return items[i](gtx) })
	u.bottomFade(gtx, &p.list, len(items), d.Size, colElevated)
	return d
}

// textSizeChoice picks the Text size with a segmented control.
func (u *UI) textSizeChoice(gtx layout.Context) layout.Dimensions {
	sel := 1
	for i, v := range textScales {
		if v == u.d.Settings.TextScale {
			sel = i
		}
	}
	labels := textScaleLabels
	// Too narrow for five segments (small window, large text): a pop-up
	// button with the same choices.
	mg := gtx.Disabled() // measuring only: takes no input
	mg.Constraints.Max.X = 1 << 20
	m := op.Record(gtx.Ops)
	nat, _ := u.segmented(mg, &u.set.textSize, labels, nil, sel)
	m.Stop()
	if nat.Size.X > gtx.Constraints.Max.X {
		b := &u.set.textSizePop
		if b.Clicked(gtx) {
			items := make([]MenuItem, len(labels))
			for i, l := range labels {
				items[i] = MenuItem{Label: l, Selected: i == sel}
			}
			u.openMenu(b, items, func(i int) {
				if i != sel {
					u.pickTextScale(i)
				}
			}, TipBelow)
		}
		d := u.popupButton(gtx, b, labels[sel], nil)
		u.menuAnchor(gtx, b, d.Size)
		return d
	}
	d, k := u.segmented(gtx, &u.set.textSize, labels, nil, sel)
	if k >= 0 {
		u.pickTextScale(k)
	}
	return d
}

// appearanceRow is System / Light / Dark, each a small picture of a window.
func (u *UI) appearanceRow(gtx layout.Context) layout.Dimensions {
	p := &u.prefs
	cur := map[string]int{"": 0, "light": 1, "dark": 2}[u.d.Settings.Appearance]
	names := []string{"System", "Light", "Dark"}
	return layout.UniformInset(gap3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 5)
		for i := range names {
			if i > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: gap4}.Layout))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				b := &p.looks[i]
				return b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					semantic.RadioButton.Add(gtx.Ops)
					semantic.LabelOp(names[i]).Add(gtx.Ops)
					semantic.SelectedOp(i == cur).Add(gtx.Ops)
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							// The preview sits inset in the clickable, which clips
							// its content: the ring around it fits inside, so it
							// scrolls, clips and fades with the panel.
							pw, ph := gtx.Dp(80), gtx.Dp(52)
							g := gtx.Dp(3)
							pad := g + gtx.Dp(2)
							off := op.Offset(image.Pt(pad, pad)).Push(gtx.Ops)
							u.lookPreview(gtx, image.Pt(pw, ph), i)
							if i == cur {
								rr := image.Rect(-g, -g, pw+g, ph+g)
								paint.FillShape(gtx.Ops, colAccent, clip.Stroke{Path: clip.UniformRRect(rr, gtx.Dp(8)+g).Path(gtx.Ops), Width: float32(gtx.Dp(2))}.Op())
							}
							u.focusRing(gtx, b, image.Pt(pw, ph), 8)
							off.Pop()
							return layout.Dimensions{Size: image.Pt(pw+2*pad, ph+2*pad)}
						}),
						layout.Rigid(layout.Spacer{Height: 6}.Layout),
						layout.Rigid(u.text(tsCaption, colText, names[i]).Layout),
					)
				})
			}))
		}
		return layout.Flex{}.Layout(gtx, children...)
	})
}

// lookPreview draws a tiny window in an appearance: 0 System (half light,
// half dark), 1 Light, 2 Dark.
func (u *UI) lookPreview(gtx layout.Context, size image.Point, which int) {
	r := gtx.Dp(8)
	defer clip.UniformRRect(image.Rectangle{Max: size}, r).Push(gtx.Ops).Pop()
	draw := func(p Palette, x0, x1 int) {
		st := clip.Rect(image.Rect(x0, 0, x1, size.Y)).Push(gtx.Ops)
		paint.Fill(gtx.Ops, p.Bg)
		paint.FillShape(gtx.Ops, p.Sidebar, clip.UniformRRect(image.Rect(gtx.Dp(4), gtx.Dp(4), size.X*3/10, size.Y-gtx.Dp(4)), gtx.Dp(3)).Op(gtx.Ops))
		paint.FillShape(gtx.Ops, colAccent, clip.UniformRRect(image.Rect(gtx.Dp(7), gtx.Dp(9), size.X*3/10-gtx.Dp(3), gtx.Dp(14)), gtx.Dp(2)).Op(gtx.Ops))
		for k := 0; k < 3; k++ {
			x := size.X*3/10 + gtx.Dp(5) + k*(size.X*7/10-gtx.Dp(8))/3
			paint.FillShape(gtx.Ops, p.Surface, clip.UniformRRect(image.Rect(x, gtx.Dp(14), x+(size.X*7/10-gtx.Dp(14))/3, gtx.Dp(30)), gtx.Dp(2)).Op(gtx.Ops))
		}
		st.Pop()
	}
	switch which {
	case 1:
		draw(lightPalette, 0, size.X)
	case 2:
		draw(darkPalette, 0, size.X)
	default:
		draw(lightPalette, 0, size.X/2)
		draw(darkPalette, size.X/2, size.X)
	}
	paint.FillShape(gtx.Ops, colSeparator, clip.Stroke{Path: clip.UniformRRect(image.Rectangle{Max: size}, r).Path(gtx.Ops), Width: float32(hairline(gtx))}.Op())
}

// accentRow is the accent swatches: System (the computer's), then the nine.
func (u *UI) accentRow(gtx layout.Context) layout.Dimensions {
	p := &u.prefs
	cur := 0
	for i, a := range accents {
		if a.ID == u.d.Settings.Accent {
			cur = i + 1
		}
	}
	return layout.UniformInset(gap3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return flowLayout(gtx, gtx.Dp(gap2), len(p.swatches), func(gtx layout.Context, i int) layout.Dimensions {
			b := &p.swatches[i]
			name := "System accent"
			if i > 0 {
				name = accents[i-1].Name
			}
			d := b.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				semantic.RadioButton.Add(gtx.Ops)
				semantic.LabelOp(name).Add(gtx.Ops)
				semantic.SelectedOp(i == cur).Add(gtx.Ops)
				s := gtx.Dp(28)
				c := gtx.Dp(20)
				off := op.Offset(image.Pt((s-c)/2, (s-c)/2)).Push(gtx.Ops)
				if i == 0 { // System: four colours
					cols := []color.NRGBA{accents[0].Base, accents[1].Base, accents[4].Base, accents[6].Base}
					for q, col := range cols {
						st := clip.Rect(image.Rect((q%2)*c/2, (q/2)*c/2, (q%2+1)*c/2, (q/2+1)*c/2)).Push(gtx.Ops)
						paint.FillShape(gtx.Ops, col, clip.Ellipse{Max: image.Pt(c, c)}.Op(gtx.Ops))
						st.Pop()
					}
				} else {
					paint.FillShape(gtx.Ops, accents[i-1].Base, clip.Ellipse{Max: image.Pt(c, c)}.Op(gtx.Ops))
				}
				off.Pop()
				if i == cur {
					lw := gtx.Dp(2) // inside the swatch's area, which cuts off what goes past it
					ring := clip.Ellipse{Min: image.Pt(lw/2, lw/2), Max: image.Pt(s-lw/2, s-lw/2)}
					paint.FillShape(gtx.Ops, colText, clip.Stroke{Path: ring.Path(gtx.Ops), Width: float32(lw)}.Op())
				}
				u.focusRing(gtx, b, image.Pt(s, s), unit.Dp(14))
				return layout.Dimensions{Size: image.Pt(s, s)}
			})
			u.tooltip(gtx, b, name, TipBelow, d.Size)
			return d
		})
	})
}

// aboutHeader is the app's mark, name and version, centred.
func (u *UI) aboutHeader(gtx layout.Context) layout.Dimensions {
	version := u.d.Version
	if version == "" {
		version = "Development build"
	}
	return layout.UniformInset(gap5).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return appMark(gtx, 64) }),
			layout.Rigid(layout.Spacer{Height: gap3}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.text(tsTitle, colText, "Tapo Viewer")
				l.Alignment = text.Middle
				return l.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.text(tsCaption, colTextSecondary, version)
				l.Alignment = text.Middle
				return l.Layout(gtx)
			}),
		)
	})
}

// textScaleLabels are the Text size choices' labels ("90 %" …).
var textScaleLabels = func() []string {
	l := make([]string, len(textScales))
	for i, v := range textScales {
		l[i] = fmt.Sprintf("%.0f %%", v*100)
	}
	return l
}()
