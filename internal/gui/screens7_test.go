package gui

import (
	"image/color"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/key"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func TestScreens_Stage7(t *testing.T) {
	// The Live screen with the recent events strip.
	u, _, fe := eventsUI(t, 20)
	tints := []color.RGBA{{220, 120, 60, 255}, {60, 160, 220, 255}, {120, 200, 90, 255}, {200, 80, 160, 255}}
	_ = fe
	u.ShowGrid() // leave and re-enter Live: the strip reloads
	u.ShowCameras()
	u.Drain()
	frame(u, 1280, 860)
	u.Drain()
	shoot(t, u, 1280, 860, "live-recent")

	// Events side by side with a clip.
	clip := &fakeClip{dur: 16 * time.Second, pos: 6 * time.Second, frame: testPicture(1280, 720, tints[1]), state: video.ClipPlaying}
	u.d.NewClip = func(tapo.Event) Clip { return clip }
	u.ShowEvents()
	u.Drain()
	frame(u, 1280, 800)
	u.selectEvent(u.evs.items[0])
	frame(u, 1280, 800)
	u.Drain()
	shoot(t, u, 1280, 800, "events-split-1280")

	// The shortcut sheet.
	u.openShortcuts()
	shoot(t, u, 1280, 800, "shortcuts")
	u.closeDialog()

	// The camera panel's Pan & tilt and Events tabs.
	v, _, feeds, _, _ := ptzUI(t)
	v.d.Events = func() Events { return fe }
	f := feeds.feed(v.cameraID)
	f.frame, f.status = testPicture(1280, 720, tints[2]), video.Status{State: video.Playing}
	frame(v, 1280, 800)
	v.togglePanel()
	v.setPanelTab(tabPTZ)
	v.pointerMoved()
	shoot(t, v, 1280, 800, "camera-panel-ptz")
	v.setPanelTab(tabEvents)
	frame(v, 1280, 800)
	v.Drain()
	shoot(t, v, 1280, 800, "camera-panel-events")

	// A tooltip and a keyboard focus ring.
	w, wa, wfeeds := signedInUI(t, 4)
	wf := wfeeds.feed(wa.cams[0].DeviceID)
	w.OpenCamera(wa.cams[0].DeviceID)
	wf.frame, wf.status = testPicture(1280, 720, tints[0]), video.Status{State: video.Playing}
	c := &clock{t: time.Now()}
	w.d.Now = c.now
	w.pointerMoved()
	var x routed
	x.frame(w, 1280, 800)
	fs, ok := boundsOf(&x, "Fullscreen (F)")
	if !ok {
		t.Fatal("no Fullscreen button")
	}
	x.send(pointer.Move, f32.Pt(float32(fs.Min.X+fs.Dx()/2), float32(fs.Min.Y+fs.Dy()/2)), 0) // over Fullscreen
	x.frame(w, 1280, 800)
	c.advance(time.Second)
	w.pointerMoved()
	x.frame(w, 1280, 800)
	shootRouted(t, w, &x, 1280, 800, "tooltip") // the same router: the hover stays
	for i := 0; i < 40 && w.ringTag != &w.cam.snap; i++ {
		x.r.MoveFocus(key.FocusForward)
		x.frame(w, 1280, 800)
	}
	if w.ringTag != &w.cam.snap {
		t.Fatalf("Tab never reached Snapshot (ring on %v)", w.ringTag)
	}
	w.ringTag = nil
	shootRouted(t, w, &x, 1280, 800, "focus-ring")
}
