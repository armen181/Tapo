package gui

import (
	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/unit"
)

// Run opens the Tapo Viewer window and returns when it is closed. Call it
// from a goroutine and app.Main from the main goroutine.
func Run(d Deps) error {
	w := new(app.Window)
	w.Option(app.Title("Tapo Viewer"), app.Size(unit.Dp(1280), unit.Dp(800)), app.MinSize(unit.Dp(360), unit.Dp(480)))
	if d.Fullscreen == nil {
		d.Fullscreen = func(on bool) {
			if on {
				w.Option(app.Fullscreen.Option())
			} else {
				w.Option(app.Windowed.Option())
			}
		}
	}
	if d.SetTitle == nil {
		d.SetTitle = func(s string) { w.Option(app.Title(s)) }
	}
	if d.Raise == nil {
		d.Raise = func() { w.Perform(system.ActionRaise) }
	}
	u := NewUI(d)
	u.invalidate = w.Invalidate
	if d.SetInvalidate != nil {
		d.SetInvalidate(w.Invalidate)
	}
	u.Start()
	var ops op.Ops
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			u.Stop()
			return e.Err
		case app.ConfigEvent:
			u.setWindowMode(e.Config.Mode == app.Fullscreen)
			u.windowConfigFocus(e.Config.Focused)
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			u.Layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}
