package gui

import (
	"image/color"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
)

func TestCapsules_InsidePictureWhenBarThin(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	frame(u, 1280, 760) // 16:9 picture: bars of 20 px
	pic := u.cam.picRect
	if pic.Min.Y != 20 {
		t.Fatalf("picture %v, want 20 px bars", pic)
	}
	if top := u.cam.capTop; !top.In(pic) {
		t.Fatalf("top capsule %v straddles the bar; picture %v", top, pic)
	}
	if bar := u.cam.capBar; !bar.In(pic) {
		t.Fatalf("bottom capsule %v straddles the bar; picture %v", bar, pic)
	}
}

func TestCapsules_InBarWhenTall(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	frame(u, 1280, 1000) // bars of 140 px
	pic := u.cam.picRect
	if top := u.cam.capTop; top.Max.Y > pic.Min.Y {
		t.Fatalf("top capsule %v over the picture %v, want it in the bar", top, pic)
	}
	if bar := u.cam.capBar; bar.Min.Y < pic.Max.Y {
		t.Fatalf("bottom capsule %v over the picture %v, want it in the bar", bar, pic)
	}
}

func TestToast_AboveBottomCapsule(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.pointerMoved()
	frame(u, 1280, 800)
	u.toastFor("Something happened", 4*time.Second)
	frame(u, 1280, 800)
	bar := u.cam.capBar.Add(u.cam.videoRect.Min)
	if u.toastRect.Empty() || u.toastRect.Overlaps(bar) {
		t.Fatalf("toast %v covers the bottom capsule %v", u.toastRect, bar)
	}
}

func snapshotNow(t *testing.T, u *UI, x *routed) string {
	t.Helper()
	b, ok := boundsOf(x, "Snapshot (S)")
	if !ok {
		t.Fatal("no Snapshot button")
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	u.Drain()
	x.frame(u, 1280, 800)
	files, _ := filepath.Glob(filepath.Join(u.d.SnapshotDir, "*.png"))
	if len(files) != 1 {
		t.Fatalf("snapshots %v", files)
	}
	return files[0]
}

func playingRouted(t *testing.T) (*UI, *routed) {
	t.Helper()
	u, _, _ := playing(t, 0)
	u.recordTexts = true
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	u.pointerMoved()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	return u, x
}

func TestSnapshotCard_ShowsFileNameAndFolder(t *testing.T) {
	u, x := playingRouted(t)
	var opened string
	u.d.OpenFolder = func(p string) error { opened = p; return nil }
	path := snapshotNow(t, u, x)
	if !hasText(u, "Snapshot saved") || !slices.Contains(u.lastTexts, filepath.Base(path)) {
		t.Fatalf("texts %q: want the card with the file name", u.lastTexts)
	}
	if hasText(u, filepath.Dir(path)) {
		t.Fatalf("texts %q: the card shows the name, not the folder", u.lastTexts)
	}
	b, ok := boundsOf(x, "Show in folder")
	if !ok {
		t.Fatal("no Show in folder")
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1280, 800)
	u.Drain()
	if opened != path {
		t.Fatalf("OpenFolder(%q), want %q", opened, path)
	}
}

func TestSnapshotCard_HiddenFolderButtonWithoutHook(t *testing.T) {
	u, x := playingRouted(t)
	snapshotNow(t, u, x)
	if _, ok := boundsOf(x, "Show in folder"); ok {
		t.Fatal("Show in folder without a way to open folders")
	}
	if !hasText(u, "Snapshot saved") {
		t.Fatalf("texts %q", u.lastTexts)
	}
}

func TestSnapshotCard_DismissesAndHoverHolds(t *testing.T) {
	u, x := playingRouted(t)
	u.d.Settings.KeepControls = true
	snapshotNow(t, u, x)
	shown := func(after time.Duration) bool {
		x.advance(after)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
		return hasText(u, "Snapshot saved")
	}
	if !shown(4900 * time.Millisecond) {
		t.Fatal("card gone before 5 s")
	}
	if shown(500 * time.Millisecond) {
		t.Fatal("card still there at 5.4 s")
	}
	// Again, hovered from 4.9 s.
	u2, x2 := playingRouted(t)
	u2.d.Settings.KeepControls = true
	snapshotNow(t, u2, x2)
	x2.advance(4900 * time.Millisecond)
	x2.frame(u2, 1280, 800)
	c := u2.snap.rect.Min.Add(u2.snap.rect.Max).Div(2)
	x2.send(pointer.Move, f32.Pt(float32(c.X), float32(c.Y)), 0)
	x2.frame(u2, 1280, 800)
	x2.advance(2100 * time.Millisecond)
	x2.frame(u2, 1280, 800)
	x2.frame(u2, 1280, 800)
	if !hasText(u2, "Snapshot saved") {
		t.Fatal("a hovered card hid at 7 s")
	}
	x2.send(pointer.Move, f32.Pt(100, 100), 0)
	x2.frame(u2, 1280, 800)
	x2.advance(5500 * time.Millisecond)
	x2.frame(u2, 1280, 800)
	x2.frame(u2, 1280, 800)
	if hasText(u2, "Snapshot saved") {
		t.Fatal("card still there 5.5 s after the pointer left")
	}
}

func TestSnapshot_Flash(t *testing.T) {
	u, _, _ := playing(t, 0)
	u.d.Settings.ReduceMotion = false
	p := newPix(t, 1280, 800)
	x := &routed{}
	x.advance(0)
	u.d.Now = func() time.Time { return x.now }
	u.pointerMoved()
	p.frame(t, u, x)
	x.advance(600 * time.Millisecond) // the screen's slide-in is over
	p.frame(t, u, x)
	before := p.frame(t, u, x).RGBAAt(640, 300)
	u.snapshot()
	p.frame(t, u, x)
	x.advance(30 * time.Millisecond)
	during := p.frame(t, u, x).RGBAAt(640, 300)
	x.advance(200 * time.Millisecond)
	after := p.frame(t, u, x).RGBAAt(640, 300)
	if int(during.R)+int(during.G)+int(during.B) <= int(before.R)+int(before.G)+int(before.B)+30 {
		t.Fatalf("no flash: %v before, %v at 30 ms", before, during)
	}
	if !nearColour(after, colourOf(before), 6) {
		t.Fatalf("flash still showing at 230 ms: %v (was %v)", after, before)
	}
}

func colourOf(c color.RGBA) color.NRGBA { return color.NRGBA{c.R, c.G, c.B, 255} }

func TestToast_AboveTransport(t *testing.T) {
	u, _, _ := clipEvents(t, 4)
	u.OpenEvent(u.evs.items[0])
	frame(u, 800, 700)
	frame(u, 800, 700)
	u.toastFor("Something happened", 4*time.Second)
	frame(u, 800, 700)
	if u.toastRect.Empty() || u.toastRect.Max.Y > u.ev.videoWin.Max.Y-gtx40() {
		t.Fatalf("toast %v reaches into the transport (video %v)", u.toastRect, u.ev.videoWin)
	}
}

func gtx40() int { return 40 + 12 }
