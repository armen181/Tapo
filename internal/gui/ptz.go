package gui

import (
	"context"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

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
	pad     [4]widget.Clickable // the Pan & tilt tab's pad
	stop    widget.Clickable
	heldBy  [4]*widget.Clickable // the button holding each direction
	tail    chan struct{}        // pan/tilt commands run in order
	moving  bool                 // a move is on its way: the next waits (no backlog)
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
	c := &u.cam
	c.presetName.SetText("")
	c.presetName.SingleLine, c.presetName.Submit = true, true
	c.presetFocus = true
	u.openDialog(Dialog{Title: "Save this position", Text: "Name the camera's current position to come back to it later.", Confirm: "Save", OnConfirm: u.savePreset, Body: u.presetNameField})
}

// presetNameField is the save dialog's name field; Enter saves.
func (u *UI) presetNameField(gtx layout.Context) layout.Dimensions {
	c := &u.cam
	if c.presetFocus {
		c.presetFocus = false
		u.focusTo(gtx, &c.presetName)
	}
	for {
		ev, ok := c.presetName.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			u.confirmDialog()
			return layout.Dimensions{}
		}
	}
	return u.field(gtx, &c.presetName, "Name, e.g. Gate", nil)
}

// savePreset saves the current position under the typed name and reloads
// the positions.
func (u *UI) savePreset() {
	name := strings.TrimSpace(u.cam.presetName.Text())
	if name == "" {
		u.toastErr("Give the position a name to save it")
		return
	}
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
func (u *UI) layoutPTZ(gtx layout.Context, video image.Rectangle, corner image.Point) {
	p := &u.cam.ptz
	s := gtx.Dp(120)
	bs := gtx.Dp(36)
	at := corner.Sub(image.Pt(s, s))
	ring := image.Rectangle{Max: image.Pt(s, s)}
	off := op.Offset(at).Push(gtx.Ops)
	u.videoGlass(gtx, &u.cam.glass, video.Sub(at), ring, unit.Dp(float32(s)/2/gtx.Metric.PxPerDp))
	dot := gtx.Dp(8)
	paint.FillShape(gtx.Ops, color.NRGBA{255, 255, 255, 90}, clip.Ellipse(image.Rect((s-dot)/2, (s-dot)/2, (s+dot)/2, (s+dot)/2)).Op(gtx.Ops))
	m := gtx.Dp(4)
	pos := [4]image.Point{
		dirLeft:  {m, (s - bs) / 2},
		dirRight: {s - m - bs, (s - bs) / 2},
		dirUp:    {(s - bs) / 2, m},
		dirDown:  {(s - bs) / 2, s - m - bs},
	}
	for dir := range p.arrows {
		u.cam.arrowRects[dir] = image.Rectangle{Min: at.Add(pos[dir]), Max: at.Add(pos[dir]).Add(image.Pt(bs, bs))}
		c := gtx
		c.Constraints = layout.Exact(image.Pt(bs, bs))
		layoutAt(c, pos[dir], func(gtx layout.Context) layout.Dimensions {
			return u.ptzButton(gtx, &p.arrows[dir], dir, 36, true)
		})
	}
	off.Pop()
}

var ptzIcons = [4]*Icon{icChevronLeft, icChevronRight, icChevronUp, icChevronDown}
var ptzTips = [4]string{"Turn left (←)", "Turn right (→)", "Tilt up (↑)", "Tilt down (↓)"}

// ptzButton is a press-and-hold pan/tilt button: held, the camera keeps
// turning; a quick tap moves one step.
func (u *UI) ptzButton(gtx layout.Context, btn *widget.Clickable, dir int, size unit.Dp, onVideo bool) layout.Dimensions {
	p := &u.cam.ptz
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
	} else if pressed || p.heldBy[dir] == btn {
		u.ptzUpdate(dir, pressed)
		if pressed {
			p.heldBy[dir] = btn
		} else {
			p.heldBy[dir] = nil
		}
	}
	if p.held[dir] {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(100 * time.Millisecond)})
	}
	return u.iconBtn(gtx, btn, ptzIcons[dir], ptzTips[dir], IconOpts{Size: size, OnVideo: onVideo, Plain: onVideo})
}

// layoutPTZTab is the Pan & tilt tab: a pad, the saved positions and Save.
func (u *UI) layoutPTZTab(gtx layout.Context) layout.Dimensions {
	p := &u.cam.ptz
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
	if p.stop.Clicked(gtx) {
		u.ptzStop()
	}
	pad := func(dir int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions { return u.ptzButton(gtx, &p.pad[dir], dir, 48, false) }
	}
	cell := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Exact(image.Pt(gtx.Dp(56), gtx.Dp(56)))
			if w == nil {
				return layout.Dimensions{Size: gtx.Constraints.Min}
			}
			return layout.Center.Layout(gtx, w)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: gap4, Bottom: gap2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{}.Layout(gtx, cell(nil), cell(pad(dirUp)), cell(nil))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{}.Layout(gtx, cell(pad(dirLeft)), cell(func(gtx layout.Context) layout.Dimensions {
								return u.iconBtn(gtx, &p.stop, icStop, "Stop", IconOpts{})
							}), cell(pad(dirRight)))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{}.Layout(gtx, cell(nil), cell(pad(dirDown)), cell(nil))
						}),
					)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4, Top: gap2, Bottom: gap2}.Layout(gtx, u.text(tsCallout, colTextSecondary, "Saved positions").Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if len(presets) == 0 {
				return layout.Inset{Left: gap4, Right: gap4, Bottom: gap2}.Layout(gtx, u.text(tsBody, colTextSecondary, "None yet").Layout)
			}
			return layout.Inset{Left: gap4, Right: gap4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return flowLayout(gtx, gtx.Dp(gap2), len(presets), func(gtx layout.Context, i int) layout.Dimensions {
					label := presets[i].Name
					if i < 9 {
						label = itoa(i+1) + " · " + label
					}
					return u.chip(gtx, &p.presets[i], label, false)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: gap4, Right: gap4, Top: gap3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &p.add, "Save position", BtnOpts{Variant: Secondary, Icon: savePositionIcon})
			})
		}),
	)
}

// flowLayout lays n items left to right, wrapping to new rows.
func flowLayout(gtx layout.Context, gap, n int, item func(gtx layout.Context, i int) layout.Dimensions) layout.Dimensions {
	maxW := gtx.Constraints.Max.X
	x, y, rowH, width := 0, 0, 0, 0
	for i := 0; i < n; i++ {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Min = image.Point{}
		d := item(g, i)
		c := m.Stop()
		if x > 0 && x+d.Size.X > maxW {
			x, y, rowH = 0, y+rowH+gap, 0
		}
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		c.Add(gtx.Ops)
		off.Pop()
		x += d.Size.X + gap
		rowH = max(rowH, d.Size.Y)
		width = max(width, x-gap)
	}
	return layout.Dimensions{Size: image.Pt(width, y+rowH)}
}

// savePositionIcon is the Save position button's icon.
var savePositionIcon = icAdd
