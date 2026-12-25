package gui

import (
	"context"
	"image"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"tapo-go/internal/tapo"
)

// Pan/tilt directions.
const (
	dirLeft = iota
	dirRight
	dirUp
	dirDown
)

const (
	ptzStep   = 10                     // motorMove step
	ptzRepeat = 400 * time.Millisecond // while an arrow is held
)

// ptzState is the pan/tilt controls of the camera view.
type ptzState struct {
	arrows  [4]widget.Clickable
	held    [4]bool
	next    [4]time.Time
	presets []widget.Clickable
	add     widget.Clickable
	tail    chan struct{} // pan/tilt commands run in order
	moving  bool          // a move is on its way: the next waits (no backlog)
}

func dirStep(dir int) (dx, dy int) {
	switch dir {
	case dirLeft:
		return -ptzStep, 0
	case dirRight:
		return ptzStep, 0
	case dirUp:
		return 0, ptzStep
	}
	return 0, -ptzStep
}

// ptzVisible: the camera can pan/tilt (it answered getPresetConfig).
func (u *UI) ptzVisible() bool {
	return u.cam.ctl.ptz && u.cam.ctl.id == u.cameraID && u.controls() != nil
}

// ptzCall sends a pan/tilt command; commands run one after another so a
// stop never overtakes the moves before it. done runs on the UI goroutine.
func (u *UI) ptzCall(what string, call func(context.Context, Controls, tapo.Device) error, done func()) {
	ctl := u.controls()
	d, ok := u.device(u.cameraID)
	if ctl == nil || !ok {
		if done != nil {
			done()
		}
		return
	}
	u.runChained(&u.cam.ptz.tail, func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), ctlTimeout)
		defer cancel()
		err := call(ctx, ctl, d)
		return func() {
			if done != nil {
				done()
			}
			if err != nil {
				u.toastFor("Couldn't "+what+": "+friendly(err), 3*time.Second)
			}
		}
	})
}

func (u *UI) ptzMove(dir int) {
	dx, dy := dirStep(dir)
	u.cam.ptz.moving = true
	u.ptzCall("move the camera", func(ctx context.Context, c Controls, d tapo.Device) error { return c.Move(ctx, d, dx, dy) },
		func() { u.cam.ptz.moving = false })
}

func (u *UI) ptzStop() {
	u.ptzCall("stop the camera", func(ctx context.Context, c Controls, d tapo.Device) error { return c.StopMove(ctx, d) }, nil)
}

// ptzHeld reports whether an arrow is held (the controls stay visible).
func (u *UI) ptzHeld() bool {
	for _, h := range u.cam.ptz.held {
		if h {
			return true
		}
	}
	return false
}

// ptzUpdate follows an arrow's pressed state each frame: a press moves a
// step, holding repeats, letting go (or leaving the arrow) stops.
func (u *UI) ptzUpdate(dir int, pressed bool) {
	p := &u.cam.ptz
	now := u.d.Now()
	switch {
	case pressed && !p.held[dir]:
		p.held[dir], p.next[dir] = true, now
	case !pressed && p.held[dir]:
		p.held[dir] = false
		u.ptzStop()
		return
	}
	if p.held[dir] && !p.moving && !now.Before(p.next[dir]) {
		u.ptzMove(dir)
		p.next[dir] = now.Add(ptzRepeat)
	}
}

func (u *UI) gotoPreset(id string) {
	u.ptzCall("turn the camera", func(ctx context.Context, c Controls, d tapo.Device) error { return c.GotoPreset(ctx, d, id) }, nil)
}

func (u *UI) openSavePreset() {
	u.cam.saveOpen = true
	u.cam.presetName.SetText("")
	u.redraw()
}

// savePreset saves the current position under the typed name and reloads
// the positions.
func (u *UI) savePreset() {
	name := strings.TrimSpace(u.cam.presetName.Text())
	if name == "" {
		return
	}
	u.cam.saveOpen = false
	ctl := u.controls()
	d, ok := u.device(u.cameraID)
	if ctl == nil || !ok {
		return
	}
	gen := u.cam.ctl.gen
	u.runChained(&u.cam.ptz.tail, func() func() {
		ctx, cancel := context.WithTimeout(context.Background(), ctlTimeout)
		defer cancel()
		if err := ctl.SavePreset(ctx, d, name); err != nil {
			return func() { u.toastFor("Couldn't save the position: "+friendly(err), 4*time.Second) }
		}
		presets, ptz, err := ctl.PTZ(ctx, d)
		return func() {
			if err == nil && gen == u.cam.ctl.gen {
				u.cam.ctl.presets, u.cam.ctl.ptz = presets, ptz
			}
			u.toastFor("Saved position “"+name+"”", 3*time.Second)
		}
	})
}

// layoutPTZ draws the arrows at the video's edges and the saved positions
// above the control bar (only with the other controls).
func (u *UI) layoutPTZ(gtx layout.Context) {
	p := &u.cam.ptz
	size := gtx.Constraints.Max
	s := gtx.Dp(44)
	m := gtx.Dp(16)
	at := [4]image.Point{
		dirLeft:  {m, (size.Y - s) / 2},
		dirRight: {size.X - m - s, (size.Y - s) / 2},
		dirUp:    {(size.X - s) / 2, m},
		dirDown:  {(size.X - s) / 2, size.Y - gtx.Dp(150) - s},
	}
	icons := [4]*widget.Icon{icChevronLeft, icChevronRight, icChevronUp, icChevronDown}
	for dir := range p.arrows {
		btn := &p.arrows[dir]
		clicked := false
		for { // this frame's presses and releases first
			if _, ok := btn.Update(gtx); !ok {
				break
			}
			clicked = true
		}
		pressed := btn.Pressed() && btn.Hovered()
		if clicked && !pressed && !p.held[dir] { // pressed and let go within one frame (a tap)
			u.ptzMove(dir)
			u.ptzStop()
		} else {
			u.ptzUpdate(dir, pressed)
		}
		if p.held[dir] {
			gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
		}
		u.cam.arrowRects[dir] = image.Rectangle{Min: at[dir], Max: at[dir].Add(image.Pt(s, s))}
		c := gtx
		c.Constraints = layout.Exact(image.Pt(s, s))
		layoutAt(c, at[dir], func(gtx layout.Context) layout.Dimensions {
			return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				pointer.CursorPointer.Add(gtx.Ops)
				bg := colorAlpha(colBlack, 140)
				if btn.Hovered() {
					bg = colorAlpha(colBlack, 200)
				}
				paint.FillShape(gtx.Ops, bg, clip.Ellipse{Max: image.Pt(s, s)}.Op(gtx.Ops))
				in := gtx.Dp(10)
				defer op.Offset(image.Pt(in, in)).Push(gtx.Ops).Pop()
				gtx.Constraints = layout.Exact(image.Pt(s-2*in, s-2*in))
				icons[dir].Layout(gtx, colText)
				return layout.Dimensions{Size: image.Pt(s, s)}
			})
		})
	}
	presets := u.cam.ctl.presets
	if len(p.presets) < len(presets) {
		p.presets = make([]widget.Clickable, len(presets))
	}
	for i, pr := range presets {
		if p.presets[i].Clicked(gtx) {
			u.gotoPreset(pr.ID)
		}
	}
	if p.add.Clicked(gtx) {
		u.openSavePreset()
	}
	row := gtx
	row.Constraints = layout.Constraints{Max: image.Pt(size.X-2*m, gtx.Dp(32))}
	layoutAt(row, image.Pt(m, size.Y-gtx.Dp(100)), func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Right: 8}.Layout(gtx, u.label(unit.Sp(13), colTextDim, "Positions").Layout)
		})}
		for i, pr := range presets {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.chip(gtx, &p.presets[i], pr.Name)
				})
			}))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.chip(gtx, &p.add, "+ Save")
		}))
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// chip is a small glassy pill button over the video.
func (u *UI) chip(gtx layout.Context, btn *widget.Clickable, label string) layout.Dimensions {
	return btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		pointer.CursorPointer.Add(gtx.Ops)
		bg := colorAlpha(colBlack, 150)
		if btn.Hovered() {
			bg = colorAlpha(colAccent, 200)
		}
		return panel(gtx, bg, 14, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 12, Top: 5, Bottom: 5}.Layout(gtx, u.label(unit.Sp(13), colText, label).Layout)
		})
	})
}

// layoutSavePreset asks for the new position's name.
func (u *UI) layoutSavePreset(gtx layout.Context) {
	c := &u.cam
	if c.saveNo.Clicked(gtx) || c.saveScrim.Clicked(gtx) {
		c.saveOpen = false
		return
	}
	if c.saveYes.Clicked(gtx) {
		u.savePreset()
		return
	}
	for {
		ev, ok := c.presetName.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			u.savePreset()
			return
		}
	}
	modalBackdrop(gtx, &c.saveScrim)
	layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		w := min(gtx.Dp(360), gtx.Constraints.Max.X-gtx.Dp(32))
		gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
		return modalPanel(gtx, &c.saveBody, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(20).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(unit.Sp(17), colText, "Save this position")
						l.Font.Weight = font.Medium
						return l.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: 12}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return panel(gtx, rgb(0x23272E), 8, func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								gtx.Constraints.Min.X = gtx.Constraints.Max.X
								e := material.Editor(u.th, &c.presetName, "Name, e.g. Door")
								e.Color, e.HintColor, e.TextSize = colText, colTextDim, unit.Sp(15)
								return e.Layout(gtx)
							})
						})
					}),
					layout.Rigid(layout.Spacer{Height: 16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return layout.Flex{Spacing: layout.SpaceStart}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.smallButton(gtx, &c.saveNo, "Cancel", false) }),
							layout.Rigid(layout.Spacer{Width: 10}.Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.smallButton(gtx, &c.saveYes, "Save", false) }),
						)
					}),
				)
			})
		})
	})
}
