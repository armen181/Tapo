package gui

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// frameClock runs layout code frame by frame on a controlled frameClock, through a
// real router, so tests see the frames an animation asks for.
type frameClock struct {
	r   input.Router
	now time.Time
}

func newFrameClock() *frameClock {
	return &frameClock{now: time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)}
}

// step lays out one frame and reports whether another frame was asked for
// and when.
func (c *frameClock) step(f func(gtx layout.Context)) (at time.Time, pending bool) {
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Now: c.now, Source: c.r.Source(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(800, 600))}
	f(gtx)
	c.r.Frame(&ops)
	return c.r.WakeupTime()
}

func TestSpring_ConvergesAndStops(t *testing.T) {
	c := newFrameClock()
	var s spring
	s.set(0)
	s.set(100)
	var v float32
	settled := false
	for i := 0; i < 75; i++ { // 1.2 s at 16 ms
		_, pending := c.step(func(gtx layout.Context) { v = s.value(gtx, springSmooth, false) })
		if !pending {
			settled = true
			break
		}
		c.now = c.now.Add(16 * time.Millisecond)
	}
	if !settled || math.Abs(float64(v-100)) > 0.01 {
		t.Fatalf("after 1.2 s: value %v settled %v", v, settled)
	}
	if _, pending := c.step(func(gtx layout.Context) { v = s.value(gtx, springSmooth, false) }); pending {
		t.Fatal("a settled spring asked for a frame")
	}
}

func TestSpring_InterruptKeepsVelocity(t *testing.T) {
	c := newFrameClock()
	var s spring
	s.set(0)
	s.set(100)
	var prev, v float32
	for i := 0; i < 7; i++ { // ~100 ms
		c.step(func(gtx layout.Context) { prev, v = v, s.value(gtx, springSmooth, false) })
		c.now = c.now.Add(16 * time.Millisecond)
	}
	if v <= prev {
		t.Fatalf("not moving up at 100 ms: %v → %v", prev, v)
	}
	s.set(0) // back
	c.step(func(gtx layout.Context) { prev, v = v, s.value(gtx, springSmooth, false) })
	if v < prev {
		t.Fatalf("retarget jumped back at once: %v → %v (velocity lost)", prev, v)
	}
	for i := 0; i < 120; i++ {
		c.now = c.now.Add(16 * time.Millisecond)
		c.step(func(gtx layout.Context) { v = s.value(gtx, springSmooth, false) })
	}
	if math.Abs(float64(v)) > 0.01 {
		t.Fatalf("did not settle at the new target: %v", v)
	}
}

func TestSpring_ReduceMotionSnaps(t *testing.T) {
	c := newFrameClock()
	var s spring
	s.set(0)
	s.set(100)
	var v float32
	if _, pending := c.step(func(gtx layout.Context) { v = s.value(gtx, springSmooth, true) }); pending || v != 100 {
		t.Fatalf("reduce motion: value %v pending %v", v, pending)
	}
}

func TestSpring_FirstSetSnaps(t *testing.T) {
	c := newFrameClock()
	var s spring
	s.set(40)
	var v float32
	if _, pending := c.step(func(gtx layout.Context) { v = s.value(gtx, springSmooth, false) }); pending || v != 40 {
		t.Fatalf("first target: value %v pending %v", v, pending)
	}
}

func TestSpring_LongGapNoJump(t *testing.T) {
	c := newFrameClock()
	var s spring
	s.set(0)
	c.step(func(gtx layout.Context) { s.value(gtx, springSmooth, false) })
	c.now = c.now.Add(10 * time.Second)
	s.set(100)
	var v float32
	c.step(func(gtx layout.Context) { v = s.value(gtx, springSmooth, false) })
	if v >= 20 {
		t.Fatalf("first frame after a long idle jumped to %v", v)
	}
}

func TestSpring_BouncyOvershoots(t *testing.T) {
	c := newFrameClock()
	var s spring
	s.set(0)
	s.set(100)
	var v, peak float32
	for i := 0; i < 120; i++ {
		c.step(func(gtx layout.Context) { v = s.value(gtx, springBouncy, false) })
		peak = max(peak, v)
		c.now = c.now.Add(16 * time.Millisecond)
	}
	if peak <= 100.5 || math.Abs(float64(v-100)) > 0.01 {
		t.Fatalf("bouncy: peak %v end %v", peak, v)
	}
	var sm spring
	sm.set(0)
	sm.set(100)
	peak = 0
	for i := 0; i < 120; i++ {
		c.step(func(gtx layout.Context) { v = sm.value(gtx, springSmooth, false) })
		peak = max(peak, v)
		c.now = c.now.Add(16 * time.Millisecond)
	}
	if peak > 100.01 {
		t.Fatalf("smooth (critically damped) overshot to %v", peak)
	}
}

func TestAnims_PrunesUnseen(t *testing.T) {
	u, _ := newTestUI(t, newFakeAccount(1))
	key := new(int)
	u.anim(key).Hover.set(true, time.Now())
	if _, ok := u.anims[key]; !ok {
		t.Fatal("anim not kept")
	}
	for i := 0; i < 121; i++ {
		frame(u, 400, 300)
	}
	if _, ok := u.anims[key]; ok {
		t.Fatal("an anim unseen for 121 frames was kept")
	}
}

func TestLoop_RequestsAt66ms(t *testing.T) {
	c := newFrameClock()
	u, _ := newTestUI(t, newFakeAccount(1))
	at, pending := c.step(func(gtx layout.Context) { u.loop(gtx) })
	if !pending || at.Sub(c.now) < 60*time.Millisecond {
		t.Fatalf("loop asked for a frame at %v (pending %v), want ≥ 60 ms ahead", at.Sub(c.now), pending)
	}
}

func TestLerpHelpers(t *testing.T) {
	if lerp(0, 10, 0.5) != 5 || easeOutCubic(0) != 0 || easeOutCubic(1) != 1 || easeOutCubic(0.5) <= 0.5 {
		t.Fatal("lerp/ease")
	}
	r := lerpRect(image.Rect(0, 0, 10, 10), image.Rect(10, 10, 30, 30), 0.5)
	if r != image.Rect(5, 5, 20, 20) {
		t.Fatalf("lerpRect = %v", r)
	}
}
