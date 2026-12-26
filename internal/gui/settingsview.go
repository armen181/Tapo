package gui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// settingsView is the Settings screen.
type settingsView struct {
	lookGen            int // bumped on entering Settings: only the newest lookups apply
	list               widget.List
	signOut, test      widget.Clickable
	alerts             map[string]*widget.Clickable
	quality            Segmented
	scaleBtns          []widget.Clickable
	notify             bool // the system has a notification tool (looked up on entering)
	keep, motion, keys widget.Clickable
	vol                widget.Float
	volDragging        bool
	ffmpeg             string // where FFmpeg was found (looked up on entering)
}

func (s *settingsView) alertBtn(id string) *widget.Clickable {
	if s.alerts == nil {
		s.alerts = map[string]*widget.Clickable{}
	}
	b, ok := s.alerts[id]
	if !ok {
		b = new(widget.Clickable)
		s.alerts[id] = b
	}
	return b
}

func (u *UI) initSettings() {
	u.onEnter[ScreenSettings] = func() {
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

// layoutSettings is the Settings screen: account, alerts, video,
// appearance and accessibility, keyboard shortcuts and about, as cards in
// one column.
func (u *UI) layoutSettings(gtx layout.Context) layout.Dimensions {
	s := &u.set
	st := u.d.Settings
	cams := u.d.Account.Cameras()
	if s.signOut.Clicked(gtx) {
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
	if s.keep.Clicked(gtx) {
		st.KeepControls = !st.KeepControls
		u.saveSettings()
	}
	if s.motion.Clicked(gtx) {
		st.ReduceMotion = !st.ReduceMotion
		u.saveSettings()
	}
	if s.keys.Clicked(gtx) {
		st.NoSingleKeys = !st.NoSingleKeys
		u.saveSettings()
	}
	pad := screenPad(widthDp(gtx))
	type section struct {
		title string
		rows  []layout.Widget
	}
	text := func(ts TypeStyle, c colorT, msg string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4, Top: gap1, Bottom: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.text(ts, c, msg)
				l.MaxLines, l.Alignment = 4, text.Start
				return l.Layout(gtx)
			})
		}
	}
	sw := func(b *widget.Clickable, title, desc string, on bool) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.switchRow(gtx, b, title, desc, on, false) }
	}
	padded := func(w layout.Widget) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4, Top: gap2, Bottom: gap2}.Layout(gtx, w)
		}
	}
	labelled := func(label string, w layout.Widget) layout.Widget {
		return padded(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.text(tsBody, colText, label).Layout),
				layout.Rigid(layout.Spacer{Height: gap2}.Layout),
				layout.Rigid(w),
			)
		})
	}
	email := u.d.Account.Status().Email
	if email == "" {
		email = "Signed in"
	}
	var sections []section
	sections = append(sections, section{"Account", []layout.Widget{
		text(tsBody, colText, email),
		padded(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &s.signOut, "Sign out", BtnOpts{Variant: Danger, Icon: icLogout})
		}),
	}})
	alertRows := []layout.Widget{text(tsBody, colTextSecondary, "Show a desktop notification when a camera sees motion or a person. Alerts check every 30 seconds while the app is open.")}
	for _, d := range cams {
		alertRows = append(alertRows, sw(s.alertBtn(d.DeviceID), d.Name(), "", st.AlertOn(d.DeviceID)))
	}
	if u.canNotify() {
		alertRows = append(alertRows, padded(func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &s.test, "Send a test notification", BtnOpts{Variant: Secondary, Icon: icBell})
		}))
	} else {
		alertRows = append(alertRows, text(tsBody, colWarn, "This system has no notification tool, so desktop alerts can't be shown."))
	}
	sections = append(sections, section{"Alerts", alertRows})
	sections = append(sections, section{"Video", []layout.Widget{
		labelled("Quality for new cameras", func(gtx layout.Context) layout.Dimensions {
			sel := 0
			if st.DefQuality == "VGA" {
				sel = 1
			}
			d, p := u.segmented(gtx, &s.quality, []string{"HD", "SD"}, nil, sel)
			if p >= 0 && p != sel {
				u.pickDefaultQuality(p)
			}
			return d
		}),
		sw(&s.keep, "Keep video controls visible", "The controls over the video don't hide", st.KeepControls),
		labelled("Listening volume", func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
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
	sections = append(sections, section{"Appearance & accessibility", []layout.Widget{
		labelled("Text size", func(gtx layout.Context) layout.Dimensions {
			sel := 1
			for i, v := range textScales {
				if v == st.TextScale {
					sel = i
				}
			}
			if len(s.scaleBtns) != len(textScales) {
				s.scaleBtns = make([]widget.Clickable, len(textScales))
			}
			for i := range s.scaleBtns {
				if s.scaleBtns[i].Clicked(gtx) && i != sel {
					u.pickTextScale(i)
				}
			}
			// Chips that wrap: five choices don't fit a narrow window in a row.
			return flowLayout(gtx, gtx.Dp(gap2), len(textScales), func(gtx layout.Context, i int) layout.Dimensions {
				return u.chip(gtx, &s.scaleBtns[i], fmt.Sprintf("%.0f %%", textScales[i]*100), i == sel)
			})
		}),
		sw(&s.motion, "Reduce motion", "Turns off animations and pulsing dots", st.ReduceMotion),
		sw(&s.keys, "Single-key shortcuts", "Keys like F, M and S in the camera view. Turn off if they get in the way.", !st.NoSingleKeys),
	}})
	var keyRows []layout.Widget
	for _, k := range shortcuts {
		keyRows = append(keyRows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(140)
						gtx.Constraints.Max.X = gtx.Dp(140)
						return u.text(tsCallout, colAccentText, k.Keys).Layout(gtx)
					}),
					layout.Flexed(1, u.text(tsBody, colText, k.What).Layout),
					layout.Rigid(u.text(tsCaption, colTextSecondary, k.Where).Layout),
				)
			})
		})
	}
	sections = append(sections, section{"Keyboard shortcuts", keyRows})
	version := u.d.Version
	if version == "" {
		version = "development build"
	}
	ffmpeg := s.ffmpeg
	if ffmpeg == "" {
		ffmpeg = "—"
	}
	settingsDir := "—"
	if st.path != "" {
		settingsDir = filepath.Dir(st.path)
	}
	sections = append(sections, section{"About", []layout.Widget{
		text(tsBody, colText, "Tapo Viewer · "+version),
		text(tsCaption, colTextSecondary, "FFmpeg: "+ffmpeg),
		text(tsCaption, colTextSecondary, "Settings: "+settingsDir),
		text(tsCaption, colTextSecondary, "Snapshots: "+u.d.SnapshotDir),
	}})
	type item struct {
		title string
		row   layout.Widget
		first bool
		last  bool
	}
	var items []item
	for _, sec := range sections {
		items = append(items, item{title: sec.title})
		for i, r := range sec.rows {
			items = append(items, item{row: r, first: i == 0, last: i == len(sec.rows)-1})
		}
	}
	s.list.Axis = layout.Vertical
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.toolbar(gtx, Toolbar{Title: "Settings"})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(u.th, &s.list).Layout(gtx, len(items), func(gtx layout.Context, i int) layout.Dimensions {
				return layout.Inset{Left: pad, Right: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(720))
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					it := items[i]
					if it.title != "" {
						return u.sectionHeader(gtx, it.title)
					}
					return u.cardRow(gtx, it.first, it.last, it.row)
				})
			})
		}),
	)
}

// colorT is a colour (short name for the closures above).
type colorT = color.NRGBA

// cardRow draws one row of a card: rounded corners on the first and last.
func (u *UI) cardRow(gtx layout.Context, first, last bool, w layout.Widget) layout.Dimensions {
	var top, bot unit.Dp
	if first {
		top = gap2
	}
	if last {
		bot = gap2
	}
	full := gtx.Constraints.Max.X
	gtx.Constraints.Min.X = 0
	m := op.Record(gtx.Ops)
	d := layout.Inset{Top: top, Bottom: bot}.Layout(gtx, w)
	c := m.Stop()
	d.Size.X = full // the card is one width, whatever the row holds
	r := gtx.Dp(rCard)
	rr := clip.RRect{Rect: image.Rectangle{Max: d.Size}}
	if first {
		rr.NW, rr.NE = r, r
	}
	if last {
		rr.SW, rr.SE = r, r
	}
	paint.FillShape(gtx.Ops, colSurface, rr.Op(gtx.Ops))
	c.Add(gtx.Ops)
	return d
}
