package gui

import (
	"context"
	"slices"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/camctl"
	"tapo-go/internal/tapo"
)

// Controls is the camera control client (internal/camctl).
type Controls interface {
	Status(ctx context.Context, d tapo.Device) (camctl.Status, error)
	SetLED(ctx context.Context, d tapo.Device, on bool) error
	SetPrivacy(ctx context.Context, d tapo.Device, on bool) error
	SetMotion(ctx context.Context, d tapo.Device, on bool, sensitivity string) error
	SetNight(ctx context.Context, d tapo.Device, mode string) error
	Reboot(ctx context.Context, d tapo.Device) error
	PTZ(ctx context.Context, d tapo.Device) ([]camctl.Preset, bool, error)
	Move(ctx context.Context, d tapo.Device, dx, dy int) error
	StopMove(ctx context.Context, d tapo.Device) error
	GotoPreset(ctx context.Context, d tapo.Device, id string) error
	SavePreset(ctx context.Context, d tapo.Device, name string) error
}

const ctlTimeout = 15 * time.Second

var (
	sensitivities = []string{"low", "medium", "high"}
	nightModes    = []string{"auto", "on", "off"}
)

// ctlState is the current camera's controls: its last known status and
// the widgets of the Controls tab.
type ctlState struct {
	id        string
	gen       int // bumped per camera: late answers for another camera are dropped
	loading   bool
	err       error
	st        camctl.Status  // what the panel shows (includes changes on their way)
	confirmed camctl.Status  // what the camera last confirmed
	pending   map[string]int // changes on their way, per field
	ptz       bool
	presets   []camctl.Preset

	led, privacy, motion widget.Clickable
	alerts               widget.Clickable // the app's own switch, not the camera's
	sensSeg, nightSeg    Segmented
	restart, retry       widget.Clickable
	list                 widget.List
	tail                 chan struct{} // changes reach the camera in the order made
}

func (u *UI) controls() Controls {
	if u.d.Controls == nil {
		return nil
	}
	return u.d.Controls()
}

// loadControls reads the current camera's status in the background.
func (u *UI) loadControls() {
	c := &u.cam.ctl
	c.gen++
	gen := c.gen
	d, ok := u.device(u.cameraID)
	c.id, c.st, c.confirmed, c.err, c.ptz, c.presets, c.loading = d.DeviceID, camctl.Status{}, camctl.Status{}, nil, false, nil, false
	c.pending = map[string]int{}
	ctl := u.controls()
	if ctl == nil || !ok {
		return
	}
	c.loading = true
	u.runChained(&c.tail, func() func() { // after changes still on their way
		ctx, cancel := context.WithTimeout(context.Background(), ctlTimeout)
		defer cancel()
		st, err := ctl.Status(ctx, d)
		presets, ptz, _ := ctl.PTZ(ctx, d)
		return func() {
			if gen != c.gen {
				return
			}
			c.loading, c.st, c.confirmed, c.err, c.ptz, c.presets = false, st, st, err, ptz, presets
		}
	})
}

// applyControl changes field at once and asks the camera. Changes reach
// the camera in order; when one fails and no newer change to the field is
// on its way, the field returns to what the camera last confirmed.
func (u *UI) applyControl(what, field string, change func(*camctl.Status), call func(context.Context, Controls, tapo.Device) error) {
	ctl := u.controls()
	d, ok := u.device(u.cameraID)
	if ctl == nil || !ok {
		return
	}
	c := &u.cam.ctl
	change(&c.st)
	c.pending[field]++
	gen := c.gen
	u.redraw()
	u.runChained(&c.tail, func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), ctlTimeout)
		defer cancel()
		err := call(ctx, ctl, d)
		return func() {
			if gen != c.gen {
				return // another camera by now
			}
			c.pending[field]--
			if err == nil {
				change(&c.confirmed)
				return
			}
			if c.pending[field] == 0 {
				copyField(field, &c.st, &c.confirmed)
			}
			u.toastFor("Couldn't change "+what+": "+friendly(err), 4*time.Second)
		}
	})
}

// copyField copies one control's value.
func copyField(field string, dst, src *camctl.Status) {
	switch field {
	case "led":
		dst.LED = src.LED
	case "privacy":
		dst.Privacy = src.Privacy
	case "motion":
		dst.Motion = src.Motion
	case "sensitivity":
		dst.Sensitivity = src.Sensitivity
	case "night":
		dst.Night = src.Night
	}
}

func (u *UI) toggleLED() {
	v := !u.cam.ctl.st.LED
	u.applyControl("Status LED", "led", func(s *camctl.Status) { s.LED = v },
		func(ctx context.Context, c Controls, d tapo.Device) error { return c.SetLED(ctx, d, v) })
}

func (u *UI) togglePrivacy() {
	v := !u.cam.ctl.st.Privacy
	u.applyControl("Privacy mode", "privacy", func(s *camctl.Status) { s.Privacy = v },
		func(ctx context.Context, c Controls, d tapo.Device) error { return c.SetPrivacy(ctx, d, v) })
}

func (u *UI) toggleMotion() {
	v, sens := !u.cam.ctl.st.Motion, u.cam.ctl.st.Sensitivity
	u.applyControl("Motion detection", "motion", func(s *camctl.Status) { s.Motion = v },
		func(ctx context.Context, c Controls, d tapo.Device) error { return c.SetMotion(ctx, d, v, sens) })
}

func (u *UI) setSensitivity(sens string) {
	on := u.cam.ctl.st.Motion
	u.applyControl("Sensitivity", "sensitivity", func(s *camctl.Status) { s.Sensitivity = sens },
		func(ctx context.Context, c Controls, d tapo.Device) error { return c.SetMotion(ctx, d, on, sens) })
}

func (u *UI) setNight(mode string) {
	u.applyControl("Night vision", "night", func(s *camctl.Status) { s.Night = mode },
		func(ctx context.Context, c Controls, d tapo.Device) error { return c.SetNight(ctx, d, mode) })
}

func (u *UI) askRestart() {
	d, _ := u.device(u.cameraID)
	u.openDialog(Dialog{Title: "Restart " + d.Name() + "?", Text: "The camera goes offline for about a minute.", Confirm: "Restart", Danger: true, OnConfirm: u.confirmRestart})
}

// confirmRestart restarts the camera after the user said yes.
func (u *UI) confirmRestart() {
	ctl := u.controls()
	d, ok := u.device(u.cameraID)
	if ctl == nil || !ok {
		return
	}
	u.runChained(&u.cam.ctl.tail, func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), ctlTimeout)
		defer cancel()
		err := ctl.Reboot(ctx, d)
		return func() {
			if err != nil {
				u.toastFor("Couldn't restart "+d.Name()+": "+friendly(err), 4*time.Second)
				return
			}
			u.toastFor("Restarting "+d.Name()+"… it will be back in about a minute", 5*time.Second)
		}
	})
}

// statusRows are the Info rows that come from the camera's status.
func statusRows(st camctl.Status) []infoRow {
	var rows []infoRow
	if st.Known["wifi"] {
		rows = append(rows, infoRow{"Wi-Fi", st.WiFiSSID + " · " + itoa(st.WiFiDBm) + " dBm"})
	}
	if st.Known["sd"] {
		v := st.SD
		switch st.SD {
		case "none":
			v = "No card"
		case "ok":
			v = "OK · " + st.SDFree + " free"
		case "full":
			v = "Full"
		}
		rows = append(rows, infoRow{"SD card", v})
	}
	return rows
}

// layoutControlsTab is the Controls tab of the camera panel.
func (u *UI) layoutControlsTab(gtx layout.Context) layout.Dimensions {
	c := &u.cam.ctl
	if c.led.Clicked(gtx) {
		u.toggleLED()
	}
	if c.privacy.Clicked(gtx) {
		u.togglePrivacy()
	}
	if c.motion.Clicked(gtx) {
		u.toggleMotion()
	}
	if c.restart.Clicked(gtx) {
		u.askRestart()
	}
	if c.alerts.Clicked(gtx) {
		u.toggleAlerts()
	}
	if c.retry.Clicked(gtx) {
		u.loadControls()
	}
	switch {
	case u.controls() == nil:
		return u.panelNote(gtx, "Camera controls aren't available.")
	case c.loading:
		return layout.Inset{Top: gap6, Bottom: gap6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.spinner(gtx, 28) })
		})
	case c.err != nil:
		return layout.Inset{Left: gap4, Right: gap4, Top: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.text(tsBody, colTextMuted, "Couldn't reach the camera: "+friendly(c.err))
					l.MaxLines = 4
					return l.Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Height: gap3}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &c.retry, "Try again", BtnOpts{Variant: Secondary, Small: true})
				}),
			)
		})
	}
	st := c.st
	var rows []layout.Widget
	section := func(title string) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: gap4, Bottom: gap1}.Layout(gtx, u.text(tsLabel, colTextMuted, title).Layout)
			})
		})
	}
	choice := func(label string, seg *Segmented, names, values []string, current string, set func(string)) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4, Top: gap1, Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if label == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Bottom: gap1}.Layout(gtx, u.text(tsBody, colText, label).Layout)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sel := slices.Index(values, current)
						d, p := u.segmented(gtx, seg, names, nil, sel)
						if p >= 0 && p != sel {
							set(values[p])
						}
						return d
					}),
				)
			})
		})
	}
	sw := func(b *widget.Clickable, title, desc string, on bool) {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap1, Right: gap1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.switchRow(gtx, b, title, desc, on, false)
			})
		})
	}
	if st.Known["led"] || st.Known["privacy"] {
		section("Camera")
	}
	if st.Known["led"] {
		sw(&c.led, "Status LED", "The light on the camera", st.LED)
	}
	if st.Known["privacy"] {
		sw(&c.privacy, "Privacy mode", "Covers the lens; no video", st.Privacy)
	}
	if st.Known["motion"] {
		section("Detection")
		sw(&c.motion, "Motion detection", "Records and alerts on motion", st.Motion)
		if st.Motion {
			choice("Sensitivity", &c.sensSeg, []string{"Low", "Medium", "High"}, sensitivities, st.Sensitivity, u.setSensitivity)
		}
	}
	if st.Known["night"] {
		section("Night vision")
		choice("", &c.nightSeg, []string{"Auto", "On", "Off"}, nightModes, st.Night, u.setNight)
	}
	if u.d.Alerts != nil {
		section("Alerts")
		sw(&c.alerts, "Desktop alerts", "Notify me about this camera's events", u.d.Settings.AlertOn(u.cameraID))
	}
	section("Maintenance")
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: gap4, Right: gap4, Top: gap1, Bottom: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.button(gtx, &c.restart, "Restart camera", BtnOpts{Variant: Danger, Icon: icRefresh})
		})
	})
	c.list.Axis = layout.Vertical
	list := material.List(u.th, &c.list)
	list.AnchorStrategy = material.Overlay
	return list.Layout(gtx, len(rows), func(gtx layout.Context, i int) layout.Dimensions { return rows[i](gtx) })
}

func (u *UI) panelNote(gtx layout.Context, msg string) layout.Dimensions {
	return layout.Inset{Left: 20, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, u.label(unit.Sp(14), colTextDim, msg).Layout)
}

// smallButton is an outlined (or, warn, reddish) text button.
func (u *UI) smallButton(gtx layout.Context, btn *widget.Clickable, label string, warn bool) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		bg, fg := rgb(0x23272E), colText
		if warn {
			fg = rgb(0xFF8A80)
		}
		if btn.Hovered() {
			bg = colBorder
		}
		return panel(gtx, bg, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 14, Right: 14, Top: 8, Bottom: 8}.Layout(gtx, u.label(unit.Sp(14), fg, label).Layout)
		})
	})
}
