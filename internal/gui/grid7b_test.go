package gui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/armen181/Tapo/internal/video"
)

// gridShown is the grid at 1280×800 with the sidebar hidden and every
// cell's feed playing a picture.
func gridShown(t *testing.T, motion bool) (*UI, *fakeFeeds, *clock) {
	t.Helper()
	u, a, feeds, c := gridUI(t)
	u.d.Settings.HideSidebar = true
	u.d.Settings.ReduceMotion = !motion
	for _, d := range a.cams {
		f := feeds.feed(d.DeviceID)
		f.frame = solidPicture(1280, 720, colorRGBA(40, 140, 200))
		f.status = video.Status{State: video.Playing}
	}
	u.ShowGrid()
	c.advance(10 * time.Second)
	return u, feeds, c
}

func TestGrid_NoHeaderStrip(t *testing.T) {
	u, _, _ := gridShown(t, false)
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	r := u.grid.rects[0].Add(u.grid.origin)
	top := -1
	for y := r.Min.Y; y < r.Max.Y; y++ {
		if nearColour(img.RGBAAt((r.Min.X+r.Max.X)/2, y), colorNRGBA(40, 140, 200), 12) {
			top = y
			break
		}
	}
	if top < 0 || top-r.Min.Y > 8 {
		t.Fatalf("the picture starts %d px below cell 0's top (%v): want no header strip above the video", top-r.Min.Y, r)
	}
}

func TestGrid_PillFadesAfterLeave(t *testing.T) {
	u, _, _ := gridShown(t, true)
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	r := u.grid.rects[0].Add(u.grid.origin)
	x.send(pointer.Move, mid(r), 0)
	for i := 0; i < 15; i++ {
		x.advance(20 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if _, ok := boundsOf(&x, "More"); !ok {
		t.Fatal("no pill while the pointer is over the cell")
	}
	x.send(pointer.Move, f32.Pt(640, 20), 0) // the toolbar
	x.frame(u, 1280, 800)
	x.advance(2900 * time.Millisecond)
	x.frame(u, 1280, 800)
	if v := u.grid.pill[0].value(layoutNow(x.now), 200*time.Millisecond, false); v < 1 {
		t.Fatalf("pill already fading 2.9 s after the pointer left (%v)", v)
	}
	x.advance(300 * time.Millisecond)
	x.frame(u, 1280, 800)
	x.advance(80 * time.Millisecond)
	x.frame(u, 1280, 800)
	if v := u.grid.pill[0].value(layoutNow(x.now), 200*time.Millisecond, false); v <= 0 || v >= 1 {
		t.Fatalf("pill at 3.28 s: %v, want part-way faded", v)
	}
	for i := 0; i < 10; i++ {
		x.advance(40 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	for _, l := range labelsIn(&x, r) {
		if l == "More" {
			t.Fatal("pill still there 3.7 s after the pointer left")
		}
	}
}

func TestGrid_PillMenu(t *testing.T) {
	u, _, _ := gridShown(t, false)
	var x routed
	x.frame(u, 1280, 800)
	r := u.grid.rects[0].Add(u.grid.origin)
	x.send(pointer.Move, mid(r), 0)
	x.frame(u, 1280, 800)
	b, ok := boundsOf(&x, "More")
	if !ok || !b.In(r) {
		t.Fatalf("More %v not in cell 0 %v", b, r)
	}
	x.click(mid(b))
	x.frame(u, 1280, 800)
	if len(u.menu.items) == 0 || u.menu.items[0].Label != "Open camera" || !strings.HasPrefix(u.menu.items[1].Label, "Swap with ") {
		t.Fatalf("cell menu %+v", u.menu.items)
	}
}

func TestGrid_RightClickMenu(t *testing.T) {
	u, _, _ := gridShown(t, false)
	var x routed
	x.frame(u, 1280, 800)
	r := u.grid.rects[1].Add(u.grid.origin)
	p := mid(r)
	x.send(pointer.Move, p, 0)
	x.send(pointer.Press, p, pointer.ButtonSecondary)
	x.send(pointer.Release, p, 0)
	x.frame(u, 1280, 800)
	var labels []string
	for _, it := range u.menu.items {
		labels = append(labels, it.Label)
	}
	if len(labels) == 0 || labels[0] != "Open camera" || !slices.ContainsFunc(labels, func(s string) bool { return strings.HasPrefix(s, "Swap with ") }) {
		t.Fatalf("right-click menu %q", labels)
	}
	u.chooseMenu(0)
	if u.Screen() != ScreenCamera || u.cameraID != u.grid.cells[1].DeviceID {
		t.Fatalf("Open camera: screen %v camera %q", u.Screen(), u.cameraID)
	}
}

func cellRectNow(u *UI, i int) image.Rectangle {
	a := u.grid.anims[u.grid.cells[i].DeviceID]
	return image.Rect(int(a.x.x), int(a.y.x), int(a.x.x+a.w.x), int(a.y.x+a.h.x))
}

func TestGrid_LayoutChangeAnimates(t *testing.T) {
	u, _, _ := gridShown(t, true)
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	old := u.grid.rects[0]
	u.setGridLayout(9)
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	now, want := cellRectNow(u, 0), u.grid.rects[0]
	if !(now.Dx() < old.Dx() && now.Dx() > want.Dx()) {
		t.Fatalf("cell 0 is %d wide 60 ms after 4 → 9 (from %d to %d)", now.Dx(), old.Dx(), want.Dx())
	}
}

func TestGrid_SwapAnimates(t *testing.T) {
	u, _, _ := gridShown(t, true)
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	from := u.grid.rects[0]
	to := u.grid.rects[1]
	u.swapCells(0, 1) // the camera of cell 0 moves to cell 1
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	now := cellRectNow(u, 1)
	if !(now.Min.X > from.Min.X && now.Min.X < to.Min.X) {
		t.Fatalf("moved camera at x=%d 60 ms after the swap (from %d to %d)", now.Min.X, from.Min.X, to.Min.X)
	}
}

func layoutNow(t time.Time) layout.Context { return layout.Context{Now: t, Ops: new(op.Ops)} }

func colorNRGBA(r, g, b uint8) color.NRGBA { return color.NRGBA{r, g, b, 255} }
