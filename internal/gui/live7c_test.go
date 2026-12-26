package gui

import (
	"image"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

// liveWithRecent is Live with a recent-events strip, on a routed clock,
// motion on.
func liveWithRecent(t *testing.T) (*UI, *routed) {
	t.Helper()
	u, _, _ := eventsUI(t, 12)
	u.d.Settings.ReduceMotion = false
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	u.ShowGrid()
	u.ShowCameras()
	u.Drain()
	x.frame(u, 1280, 800)
	u.Drain()
	steps(u, x, 1280, 800, 400*time.Millisecond)
	if len(u.recent.items) == 0 {
		t.Fatal("no recent events")
	}
	return u, x
}

func cardBounds(t *testing.T, u *UI, x *routed, i int) image.Rectangle {
	t.Helper()
	e := u.recent.items[i]
	b, ok := boundsOf(x, eventKind(e).Label+" at "+e.Camera)
	if !ok {
		t.Fatalf("no card %d", i)
	}
	return b
}

func TestRecent_CardHoverLifts(t *testing.T) {
	u, x := liveWithRecent(t)
	b := cardBounds(t, u, x, 0)
	a := u.anim(u.recentCard(u.recent.items[0].ID))
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+20), float32(b.Min.Y+20)), 0)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 500*time.Millisecond)
	if lift := a.Pos.value(layoutNow(x.now), springSmooth, false); lift < 0.95 {
		t.Fatalf("hovered card lift %v after 500 ms, want lifted", lift)
	}
}

func TestRecent_ArrowsOnlyOnHover(t *testing.T) {
	u, x := liveWithRecent(t)
	x.send(pointer.Move, f32.Pt(700, 600), 0) // over the tiles, not the strip
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	if v := u.recent.arrowsV; v != 0 {
		t.Fatalf("arrows %v with the pointer elsewhere, want hidden", v)
	}
	b := cardBounds(t, u, x, 1)
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+20), float32(b.Min.Y+20)), 0)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	if v := u.recent.arrowsV; v < 0.99 {
		t.Fatalf("arrows %v with the pointer over the strip, want shown", v)
	}
}

func TestRecent_ArrowScrollsSmoothly(t *testing.T) {
	u, x := liveWithRecent(t)
	b := cardBounds(t, u, x, 1)
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+20), float32(b.Min.Y+20)), 0)
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 300*time.Millisecond)
	rb, ok := boundsOf(x, "Scroll right")
	if !ok {
		t.Fatal("no right arrow")
	}
	start := u.recent.scrollX()
	x.click(f32.Pt(float32(rb.Min.X+rb.Dx()/2), float32(rb.Min.Y+rb.Dy()/2)))
	x.frame(u, 1280, 800)
	steps(u, x, 1280, 800, 60*time.Millisecond)
	mid := u.recent.scrollX()
	steps(u, x, 1280, 800, 800*time.Millisecond)
	end := u.recent.scrollX()
	if !(start < mid && mid < end) {
		t.Fatalf("strip offset %d → %d (60 ms) → %d: want a smooth scroll", start, mid, end)
	}
}

func TestRecent_HoverOutlineRadiusAndColour(t *testing.T) {
	u, _, _ := eventsUI(t, 12)
	u.d.Settings.Appearance = "light"
	u.ShowGrid()
	u.ShowCameras()
	u.Drain()
	p := newPix(t, 1280, 800)
	x := &routed{}
	p.frame(t, u, x)
	u.Drain()
	p.frame(t, u, x)
	b := cardBounds(t, u, x, 0)
	x.send(pointer.Move, f32.Pt(float32(b.Min.X+40), float32(b.Min.Y+40)), 0)
	p.frame(t, u, x)
	img := p.frame(t, u, x)
	// Mid-edge of the picture's top (lifted 2 dp): the outline is colControlEdge.
	y := b.Min.Y
	found := false
	for dy := -3; dy <= 1; dy++ {
		if nearColour(img.RGBAAt(b.Min.X+88, y+dy), colControlEdge, 30) {
			found = true
		}
	}
	if !found {
		t.Fatalf("no visible outline on the hovered card's top edge (%v)", img.RGBAAt(b.Min.X+88, y))
	}
	// The corner follows the picture's radius (8): 3 px in from the corner
	// on the diagonal is outside a radius-12 outline but on a radius-8 one.
	if c := img.RGBAAt(b.Min.X+2, b.Min.Y+2); nearColour(c, colBg, 3) {
		t.Fatalf("corner pixel %v is background: the outline's radius isn't the picture's", c)
	}
}

func TestRefresh_SpinsNoToast(t *testing.T) {
	u, a, _, x := liveWithThumbs(t, true) // pictures: no shimmer keeps frames coming
	block := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { close(block) }) }
	t.Cleanup(release) // a failure mustn't leave the refresh blocked
	a.refreshHook = func() { <-block }
	steps(u, x, 1280, 800, 400*time.Millisecond)
	u.refreshNow()
	x.frame(u, 1280, 800)
	if u.toast != "" {
		t.Fatalf("toast %q: Refresh shows itself on its button", u.toast)
	}
	a1 := u.live.spinAngle
	steps(u, x, 1280, 800, 100*time.Millisecond)
	if u.live.spinAngle == a1 {
		t.Fatal("the refresh glyph doesn't turn while refreshing")
	}
	release()
	u.Drain()
	steps(u, x, 1280, 800, time.Second)
	x.r.WakeupTime()
	x.frame(u, 1280, 800)
	if at, ok := x.r.WakeupTime(); ok && at.Sub(x.now) < 5*time.Second {
		t.Fatalf("a frame is due in %v after the refresh finished", at.Sub(x.now))
	}
}
