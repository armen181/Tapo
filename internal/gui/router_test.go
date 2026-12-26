package gui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/armen181/Tapo/internal/video"
)

// routed lays the UI out through Gio's real input router, so tests can send
// pointer events and see what the widgets make of them.
type routed struct {
	r   input.Router
	t   time.Duration
	now time.Time // the frame clock; zero: the wall clock
}

// advance moves the frame clock on (starting from the wall clock).
func (x *routed) advance(d time.Duration) {
	if x.now.IsZero() {
		x.now = time.Now()
	}
	x.now = x.now.Add(d)
}

func (x *routed) frame(u *UI, w, h int) {
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)),
		Now:         x.now,
		Source:      x.r.Source(),
	}
	if gtx.Now.IsZero() {
		gtx.Now = time.Now()
	}
	u.Layout(gtx)
	x.r.Frame(&ops)
}

func (x *routed) send(kind pointer.Kind, p f32.Point, buttons pointer.Buttons) {
	x.t += 30 * time.Millisecond
	x.r.Queue(pointer.Event{Kind: kind, Source: pointer.Mouse, Position: p, Buttons: buttons, Time: x.t})
}

func (x *routed) click(p f32.Point) {
	x.send(pointer.Press, p, pointer.ButtonPrimary)
	x.send(pointer.Release, p, 0)
}

func TestInfoSheet_AbsorbsClicks(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	var calls []bool
	u.d.Fullscreen = func(on bool) { calls = append(calls, on) }
	f := feeds.feed(a.cams[0].DeviceID)
	u.OpenCamera(a.cams[0].DeviceID)
	f.frame, f.status = testPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
	u.cam.panelInit, u.cam.panelOpen, u.cam.panelTab = true, true, tabInfo
	u.cam.panelSheet = sheetState{on: true, wasOn: true, f: fade{on: true}}
	var x routed
	x.frame(u, 400, 700)
	p := f32.Pt(200, 690) // inside the bottom sheet, over the video
	x.click(p)
	x.click(p) // a double click
	x.frame(u, 400, 700)
	x.frame(u, 400, 700)
	if len(calls) != 0 || u.fullscreen {
		t.Fatalf("a double click on the info sheet reached the video: fullscreen calls %v", calls)
	}
}

func TestGridDrag_IgnoresJitter(t *testing.T) {
	u, _, _ := signedInUI(t, 4)
	u.ShowGrid()
	var x routed
	x.frame(u, 1280, 800)
	name := centre(t, &x, "Camera in cell 1: Padest") // the first cell's camera name (its pill)
	x.send(pointer.Press, name, pointer.ButtonPrimary)
	x.frame(u, 1280, 800)
	x.send(pointer.Move, name.Add(f32.Pt(1, 0)), pointer.ButtonPrimary) // a hand's tremor
	x.frame(u, 1280, 800)
	if u.grid.drag != -1 {
		t.Fatal("a 1 px tremor started a drag (the preview flashes)")
	}
	x.send(pointer.Release, name.Add(f32.Pt(1, 0)), 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.gridPickerOpen() != 0 {
		t.Fatalf("the click didn't open the picker (open = %d)", u.gridPickerOpen())
	}
}

func TestGridDrag_RealDragSwaps(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.ShowGrid()
	var x routed
	x.frame(u, 1280, 800)
	o := u.grid.origin.Add(u.grid.rects[0].Min).Add(u.grid.rects[0].Size().Div(2))
	from := f32.Pt(float32(o.X), float32(o.Y)) // the first cell's video: the whole cell drags
	last := u.grid.origin.Add(u.grid.rects[3].Min).Add(u.grid.rects[3].Size().Div(2))
	to := f32.Pt(float32(last.X), float32(last.Y)) // over the last cell
	x.send(pointer.Press, from, pointer.ButtonPrimary)
	x.frame(u, 1280, 800)
	for _, p := range []f32.Point{from.Add(f32.Pt(40, 20)), from.Add(f32.Pt(300, 150)), to} {
		x.send(pointer.Move, p, pointer.ButtonPrimary)
		x.frame(u, 1280, 800)
	}
	x.send(pointer.Release, to, 0)
	x.frame(u, 1280, 800)
	if got := u.grid.cells[3].DeviceID; got != a.cams[0].DeviceID {
		t.Fatalf("cell 3 shows %s after dragging cell 0 onto it", got)
	}
}
