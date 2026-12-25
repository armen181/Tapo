package gui

import (
	"context"
	"image"
	"image/color"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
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
	sens, night          [3]widget.Clickable
	restart, retry       widget.Clickable
	yes, no              widget.Clickable // restart dialog
	scrim, dialog        widget.Clickable // dialog backdrop and body: they take the pointer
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

func (u *UI) askRestart() { u.cam.confirmRestart = true; u.redraw() }

// confirmRestart restarts the camera after the user said yes.
func (u *UI) confirmRestart() {
	u.cam.confirmRestart = false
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
	for i := range sensitivities {
		if c.sens[i].Clicked(gtx) {
			u.setSensitivity(sensitivities[i])
		}
	}
	for i := range nightModes {
		if c.night[i].Clicked(gtx) {
			u.setNight(nightModes[i])
		}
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
		return u.panelNote(gtx, "Not available")
	case c.loading:
		return layout.Inset{Top: 24, Bottom: 24}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(28), gtx.Dp(28)))
				l := material.Loader(u.th)
				l.Color = colAccent
				return l.Layout(gtx)
			})
		})
	case c.err != nil:
		return layout.Inset{Left: 20, Right: 20, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.wrapLabel(unit.Sp(14), colTextDim, "Couldn't reach the camera: "+friendly(c.err), text.Start).Layout),
				layout.Rigid(layout.Spacer{Height: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.smallButton(gtx, &c.retry, "Try again", false)
				}),
			)
		})
	}
	st := c.st
	var rows []layout.Widget
	if st.Known["led"] {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.switchRow(gtx, &c.led, "Status LED", "The light on the camera", st.LED)
		})
	}
	if st.Known["privacy"] {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.switchRow(gtx, &c.privacy, "Privacy mode", "Covers the lens; no video", st.Privacy)
		})
	}
	if st.Known["motion"] {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.switchRow(gtx, &c.motion, "Motion detection", "", st.Motion)
		})
		if st.Motion {
			rows = append(rows, func(gtx layout.Context) layout.Dimensions {
				return u.choiceRow(gtx, "Sensitivity", []string{"Low", "Medium", "High"}, sensitivities, st.Sensitivity, c.sens[:])
			})
		}
	}
	if st.Known["night"] {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.choiceRow(gtx, "Night vision", []string{"Auto", "On", "Off"}, nightModes, st.Night, c.night[:])
		})
	}
	if u.d.Alerts != nil {
		rows = append(rows, func(gtx layout.Context) layout.Dimensions {
			return u.switchRow(gtx, &c.alerts, "Desktop alerts", "Notify me about this camera's events", u.d.Settings.AlertOn(u.cameraID))
		})
	}
	rows = append(rows, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 20, Right: 20, Top: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.smallButton(gtx, &c.restart, "Restart camera", true)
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

// switchRow is a label (and hint) with an on/off switch; the whole row clicks.
func (u *UI) switchRow(gtx layout.Context, btn *widget.Clickable, label, hint string, on bool) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		return layout.Inset{Left: 20, Right: 20, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.label(unit.Sp(14), colText, label).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if hint == "" {
								return layout.Dimensions{}
							}
							return u.label(unit.Sp(12), colTextDim, hint).Layout(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return drawSwitch(gtx, on) }),
			)
		})
	})
}

// drawSwitch draws a pill switch: accent and knob right when on.
func drawSwitch(gtx layout.Context, on bool) layout.Dimensions {
	w, h := gtx.Dp(40), gtx.Dp(22)
	track := colBorder
	if on {
		track = colAccent
	}
	paint.FillShape(gtx.Ops, track, clip.UniformRRect(image.Rectangle{Max: image.Pt(w, h)}, h/2).Op(gtx.Ops))
	k, pad := gtx.Dp(16), gtx.Dp(3)
	x := pad
	if on {
		x = w - pad - k
	}
	knob := image.Rectangle{Min: image.Pt(x, pad), Max: image.Pt(x+k, pad+k)}
	paint.FillShape(gtx.Ops, color.NRGBA{R: 0xF5, G: 0xF5, B: 0xF5, A: 0xFF}, clip.Ellipse(knob).Op(gtx.Ops))
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// choiceRow is a label with a small segmented choice.
func (u *UI) choiceRow(gtx layout.Context, label string, names, values []string, current string, btns []widget.Clickable) layout.Dimensions {
	return layout.Inset{Left: 20, Right: 20, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(unit.Sp(13), colTextDim, label).Layout),
			layout.Rigid(layout.Spacer{Height: 6}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0 // as wide as the choices, not the panel
				return panel(gtx, rgb(0x23272E), 16, func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(3).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						children := make([]layout.FlexChild, len(names))
						for i := range names {
							children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.choice(gtx, &btns[i], names[i], values[i] == current)
							})
						}
						return layout.Flex{}.Layout(gtx, children...)
					})
				})
			}),
		)
	})
}

func (u *UI) choice(gtx layout.Context, btn *widget.Clickable, name string, selected bool) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		bg, fg := color.NRGBA{}, colTextDim
		switch {
		case selected:
			bg, fg = colAccent, colOnAccent
		case btn.Hovered():
			bg = colSurfaceHover
		}
		return panel(gtx, bg, 13, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(unit.Sp(13), fg, name)
				l.Font.Weight = font.Medium
				return l.Layout(gtx)
			})
		})
	})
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

// layoutRestartDialog asks before restarting the camera.
func (u *UI) layoutRestartDialog(gtx layout.Context) {
	c := &u.cam.ctl
	if c.no.Clicked(gtx) || c.scrim.Clicked(gtx) {
		u.cam.confirmRestart = false
		return
	}
	if c.yes.Clicked(gtx) {
		u.confirmRestart()
		return
	}
	d, _ := u.device(u.cameraID)
	modalBackdrop(gtx, &c.scrim)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(360), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
		return modalPanel(gtx, &c.dialog, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(unit.Sp(17), colText, "Restart "+d.Name()+"?")
						l.Font.Weight = font.Medium
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 8}.Layout),
					layout.Rigid(u.wrapLabel(unit.Sp(14), colTextDim, "It will be offline for about a minute.", text.Start).Layout),
					layout.Rigid(layout.Spacer{Height: 18}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Spacing: layout.SpaceStart}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.smallButton(gtx, &c.no, "Cancel", false) }),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.smallButton(gtx, &c.yes, "Restart", true) }),
						)
					}),
				)
			})
		})
	})
}

// modalBackdrop dims the window and takes every click outside the dialog
// (a click there cancels it), so nothing underneath reacts.
func modalBackdrop(gtx layout.Context, scrim *widget.Clickable) {
	full := gtx.Constraints.Max
	scrim.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		paint.FillShape(gtx.Ops, colScrim, clip.Rect{Max: full}.Op())
		return layout.Dimensions{Size: full}
	})
}

// modalPanel is the dialog body; it takes clicks that miss its buttons.
func modalPanel(gtx layout.Context, body *widget.Clickable, w layout.Widget) layout.Dimensions {
	return body.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return panel(gtx, colSurface, 14, w)
	})
}
