package gui

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

// Motion (spec "Stage 7b: Motion"): springs for anything that moves or
// resizes (interruptible: a new target keeps the current velocity) and
// fades (fade, kit.go) for opacity. Both ask for frames only while they
// change, and are instant with Reduce motion.

// springSpec is a spring's feel, as SwiftUI describes it: the period of
// the undamped oscillation and the damping ratio (1: no overshoot).
type springSpec struct{ Response, Damping float32 }

var (
	springSnappy = springSpec{0.25, 1}
	springSmooth = springSpec{0.4, 1}
	springBouncy = springSpec{0.35, 0.75}
)

// spring is a value moving toward a target. The first target is taken at
// once (nothing animates from zero when a view first appears).
type spring struct {
	x, v, tgt float32
	last      time.Time // the previous step; zero: the next step has dt = 0
	active    bool      // moving toward tgt
	init      bool      // a target was set
}

// set moves the target; an animation already running keeps its velocity.
func (s *spring) set(t float32) {
	if !s.init {
		s.x, s.tgt, s.init = t, t, true
		return
	}
	if t == s.tgt {
		return
	}
	s.tgt = t
	if !s.active {
		s.active, s.last = true, time.Time{}
	}
}

// shift moves the value and its target by d: what it follows moved as a
// whole (an animation toward it goes on).
func (s *spring) shift(d float32) { s.x, s.tgt = s.x+d, s.tgt+d }

// snap jumps to v and stops.
func (s *spring) snap(v float32) {
	s.x, s.v, s.tgt, s.active, s.init = v, 0, v, false, true
}

func (s *spring) target() float32 { return s.tgt }
func (s *spring) moving() bool    { return s.active }

// value advances the spring to gtx.Now and returns where it is, asking
// for another frame while it moves.
func (s *spring) value(gtx layout.Context, spec springSpec, reduce bool) float32 {
	if !s.active {
		return s.x
	}
	if reduce {
		s.snap(s.tgt)
		return s.x
	}
	if s.last.IsZero() {
		s.last = gtx.Now
	}
	dt := float32(gtx.Now.Sub(s.last).Seconds())
	s.last = gtx.Now
	dt = min(max(dt, 0), 0.064)
	w := 2 * math.Pi / float64(spec.Response)
	k := float32(w * w)
	c := 2 * spec.Damping * float32(w)
	for dt > 0 {
		h := min(dt, 0.004)
		a := -k*(s.x-s.tgt) - c*s.v
		s.v += a * h
		s.x += s.v * h
		dt -= h
	}
	eps := min(0.005*max(1, abs32(s.tgt)), 0.5) // half a pixel at most: a far target doesn't end in a jump
	if abs32(s.x-s.tgt) < eps && abs32(s.v) < eps*10 {
		s.snap(s.tgt)
		return s.x
	}
	gtx.Execute(op.InvalidateCmd{})
	return s.x
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// widgetAnim is the motion state of one control, kept by its tag.
type widgetAnim struct {
	Hover fade   // the hover fill
	Press spring // the press scale
	Focus fade   // the focus ring settling in
	Pos   spring // a position (switch knob, tick)

	origin    image.Point // where the control is in the window (from the pointer)
	hasOrigin bool
	seen      int // the frame it was last used
}

// anim gives a control's motion state (made on first use).
func (u *UI) anim(tag any) *widgetAnim {
	if u.anims == nil {
		u.anims = map[any]*widgetAnim{}
	}
	a, ok := u.anims[tag]
	if !ok {
		a = &widgetAnim{}
		u.anims[tag] = a
	}
	a.seen = u.frameNo
	return a
}

// pruneAnims drops the state of controls not drawn for 120 frames.
func (u *UI) pruneAnims() {
	for k, a := range u.anims {
		if u.frameNo-a.seen > 120 {
			delete(u.anims, k)
		}
	}
}

// loopEvery paces looping animations (activity indicator, pulses, the
// sign-in background): about 15 frames a second is smooth enough for
// them and keeps the idle CPU low.
const loopEvery = 66 * time.Millisecond

// loop asks for the next frame of a looping animation.
func (u *UI) loop(gtx layout.Context) {
	gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(loopEvery)})
}

func easeOutCubic(t float32) float32 {
	t = clamp01(t)
	return 1 - (1-t)*(1-t)*(1-t)
}

func lerp(a, b, t float32) float32 { return a + (b-a)*t }

func lerpColor(a, b color.NRGBA, t float32) color.NRGBA {
	l := func(x, y uint8) uint8 { return uint8(math.Round(float64(lerp(float32(x), float32(y), t)))) }
	return color.NRGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

func lerpRect(a, b image.Rectangle, t float32) image.Rectangle {
	l := func(x, y int) int { return int(math.Round(float64(lerp(float32(x), float32(y), t)))) }
	return image.Rect(l(a.Min.X, b.Min.X), l(a.Min.Y, b.Min.Y), l(a.Max.X, b.Max.X), l(a.Max.Y, b.Max.Y))
}
