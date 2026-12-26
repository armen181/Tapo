package gui

import (
	"image"
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/video"
)

// liveWithThumbs is Live with every camera showing a picture, motion as
// asked, on a routed clock.
func liveWithThumbs(t *testing.T, motion bool) (*UI, *fakeAccount, *fakeFeeds, *routed) {
	t.Helper()
	u, a, feeds := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = !motion
	for i, d := range a.cams {
		f := feeds.feed(d.DeviceID)
		f.thumb, f.thumbAt = solidPicture(640, 360, colorRGBA(uint8(60+40*i), 160, 90)), time.Now()
		f.avail = video.Online
	}
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	x.frame(u, 1280, 800)
	x.advance(time.Second)
	x.frame(u, 1280, 800)
	return u, a, feeds, x
}

func clickTile(t *testing.T, u *UI, x *routed, name string) image.Rectangle {
	t.Helper()
	tb := tileBounds(t, x, u, name)
	p := f32.Pt(float32(tb.Min.X+tb.Dx()/2), float32(tb.Min.Y+tb.Dy()/2))
	x.send(pointer.Move, p, 0)
	x.frame(u, 1280, 800)
	x.click(p)
	x.frame(u, 1280, 800)
	return tb
}

func TestOpen_ZoomsFromTile(t *testing.T) {
	u, _, _, x := liveWithThumbs(t, true)
	tb := clickTile(t, u, x, "Padest")
	if u.Screen() != ScreenCamera {
		t.Fatal("the tile didn't open the camera")
	}
	x.frame(u, 1280, 800) // the camera view's first frame starts the zoom
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	r := u.cam.zoomRect.Add(u.cam.videoRect.Min)
	full := u.cam.videoRect
	if !(r.Min.X < tb.Min.X || r.Max.X > tb.Max.X) || r.Dx() >= full.Dx() || r.Dx() <= tb.Dx() {
		t.Fatalf("at 60 ms the picture is %v: want it between the tile %v and the view %v", r, tb, full)
	}
	for i := 0; i < 40; i++ { // 640 ms of 16 ms frames (springs step at most 64 ms)
		x.advance(16 * time.Millisecond)
		x.frame(u, 1280, 800)
	}
	if r := u.cam.zoomRect.Add(u.cam.videoRect.Min); r != full {
		t.Fatalf("settled picture %v, want the view %v", r, full)
	}
}

func TestOpen_NoPushWhenZooming(t *testing.T) {
	u, _, _, x := liveWithThumbs(t, true)
	clickTile(t, u, x, "Padest")
	x.frame(u, 1280, 800)
	x.advance(60 * time.Millisecond)
	x.frame(u, 1280, 800)
	if u.transOffset != (image.Point{}) {
		t.Fatalf("screen offset %v while zooming: the zoom replaces the push", u.transOffset)
	}
}

func TestOpen_PosterUntilFirstFrame(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[0].DeviceID)
	f.thumb = solidPicture(640, 360, colorRGBA(220, 120, 60))
	p := newPix(t, 1280, 800)
	x := &routed{}
	u.OpenCamera(a.cams[0].DeviceID)
	p.frame(t, u, x)
	c := p.frame(t, u, x).RGBAAt(640, 400)
	if int(c.R)+int(c.G)+int(c.B) < 60 || c.R <= c.B {
		t.Fatalf("centre %v before the first frame: want the camera's last picture (dimmed), not black", c)
	}
	f.mu.Lock()
	f.frame, f.status = solidPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
	f.mu.Unlock()
	p.frame(t, u, x)
	if c := p.frame(t, u, x).RGBAAt(640, 400); !nearColour(c, color.NRGBA{40, 140, 200, 255}, 8) {
		t.Fatalf("centre %v after the first frame (reduce motion: no fade)", c)
	}
}

func TestOpen_ReduceMotionNoZoom(t *testing.T) {
	u, _, _, x := liveWithThumbs(t, false)
	clickTile(t, u, x, "Padest")
	x.frame(u, 1280, 800)
	if r := u.cam.zoomRect.Add(u.cam.videoRect.Min); r != u.cam.videoRect {
		t.Fatalf("Reduce motion: picture at %v on the first frame, want %v", r, u.cam.videoRect)
	}
}

func TestGrid_StartingCellShowsPoster(t *testing.T) {
	u, a, feeds, c := gridUI(t)
	u.d.Settings.HideSidebar = true
	for _, d := range a.cams {
		f := feeds.feed(d.DeviceID)
		f.thumb = solidPicture(640, 360, colorRGBA(220, 120, 60))
		f.status = video.Status{State: video.Connecting}
	}
	u.ShowGrid()
	c.advance(10 * time.Second)
	p := newPix(t, 1280, 800)
	var x routed
	p.frame(t, u, &x)
	img := p.frame(t, u, &x)
	for i := 0; i < 4 && i < len(u.grid.rects); i++ {
		r := u.grid.rects[i].Add(u.grid.origin)
		px := img.RGBAAt(r.Min.X+r.Dx()/4, r.Min.Y+r.Dy()/4)
		if int(px.R)+int(px.G)+int(px.B) < 60 {
			t.Fatalf("cell %d shows black (%v) while starting: want its last picture", i, px)
		}
	}
}

func TestSwitch_UsesNewCameraPoster(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	u.d.Settings.ReduceMotion = false
	f0 := feeds.feed(a.cams[0].DeviceID)
	f0.frame, f0.status = solidPicture(1280, 720, colorRGBA(40, 140, 200)), video.Status{State: video.Playing}
	f1 := feeds.feed(a.cams[1].DeviceID)
	f1.thumb = solidPicture(640, 360, colorRGBA(230, 90, 40))
	p := newPix(t, 1280, 800)
	x := &routed{}
	x.advance(0)
	u.OpenCamera(a.cams[0].DeviceID)
	p.frame(t, u, x)
	x.advance(time.Second)
	p.frame(t, u, x)
	x.key("]", 0)
	p.frame(t, u, x)
	x.advance(50 * time.Millisecond)
	c := p.frame(t, u, x).RGBAAt(640, 400)
	if c.R <= c.B {
		t.Fatalf("centre %v after ]: want the new camera's picture (warm), not the old frame (blue)", c)
	}
}
