package gui

import (
	"image/color"
	"slices"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/camctl"
	"github.com/armen181/Tapo/internal/video"
)

func ptzUI(t *testing.T) (*UI, *fakeAccount, *fakeFeeds, *fakeControls, *clock) {
	t.Helper()
	u, a, feeds, ctl := controlsUI(t)
	ctl.ptz = true
	ctl.presets = []camctl.Preset{{ID: "1", Name: "darpas"}, {ID: "2", Name: "hayat"}, {ID: "3", Name: "ners"}}
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	u.d.Now = c.now
	u.OpenCamera(a.cams[8].DeviceID) // mejtex, a C216
	u.Drain()
	return u, a, feeds, ctl, c
}

func (c *fakeControls) moveLog() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.moves...)
}

func TestPTZ_ShownOnlyWithMotor(t *testing.T) {
	u, _, _, _, _ := ptzUI(t)
	if !u.ptzVisible() {
		t.Fatal("no pan/tilt for a camera with a motor")
	}
	u2, a, _, _ := controlsUI(t) // fake without a motor
	u2.OpenCamera(a.cams[0].DeviceID)
	u2.Drain()
	if u2.ptzVisible() {
		t.Fatal("pan/tilt shown for a camera without a motor")
	}
}

func TestPTZ_PressMoves(t *testing.T) {
	u, _, _, ctl, _ := ptzUI(t)
	u.ptzUpdate(dirRight, true)
	u.ptzUpdate(dirRight, false)
	u.Drain()
	if got := ctl.moveLog(); !slices.Equal(got, []string{"move 10,0", "stop"}) {
		t.Fatalf("moves %v", got)
	}
}

func TestPTZ_HoldRepeatsAndStops(t *testing.T) {
	u, _, _, ctl, c := ptzUI(t)
	for i := 0; i < 11; i++ { // held for 1 s, one frame every 100 ms
		u.ptzUpdate(dirUp, true)
		u.Drain() // each frame applies the answers that came back
		c.advance(100 * time.Millisecond)
	}
	u.Drain()
	if got := ctl.moveLog(); !slices.Equal(got, []string{"move 0,10", "move 0,10", "move 0,10"}) {
		t.Fatalf("held 1 s: %v, want 3 moves (0, 0.4, 0.8 s)", got)
	}
	u.ptzUpdate(dirUp, false)
	c.advance(time.Second)
	u.ptzUpdate(dirUp, false)
	u.Drain()
	if got := ctl.moveLog(); len(got) != 4 || got[3] != "stop" {
		t.Fatalf("after release: %v, want exactly one stop and no more moves", got)
	}
}

func TestPTZ_GotoAndSavePreset(t *testing.T) {
	u, _, _, ctl, _ := ptzUI(t)
	u.gotoPreset("2")
	u.openSavePreset()
	u.cam.presetName.SetText("door")
	u.confirmDialog()
	u.Drain()
	if got := ctl.log(); !slices.Equal(got, []string{"goto 2", "save door"}) {
		t.Fatalf("calls %v", got)
	}
	if u.dlg.d != nil {
		t.Fatal("the save dialog stayed open")
	}
}

func TestPTZ_RouterPressRelease(t *testing.T) {
	u, _, feeds, ctl, _ := ptzUI(t)
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.cam.pad = true // the pan & tilt pad over the video (P)
	u.pointerMoved()
	var x routed
	x.frame(u, 1280, 800)
	r := u.cam.arrowRects[dirRight]                          // set by layout, relative to the video area
	p := r.Min.Add(r.Size().Div(2)).Add(u.cam.videoRect.Min) // arrows are relative to the video area
	pt := f32.Pt(float32(p.X), float32(p.Y))
	x.send(pointer.Press, pt, pointer.ButtonPrimary)
	x.frame(u, 1280, 800)
	x.send(pointer.Release, pt, 0)
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	u.Drain()
	if got := ctl.moveLog(); len(got) < 2 || got[0] != "move 10,0" || got[len(got)-1] != "stop" {
		t.Fatalf("press/release on the right arrow: %v", got)
	}
}

func TestScreens_PTZAndListen(t *testing.T) {
	u, _, feeds, _, _ := ptzUI(t)
	u.d.Now = time.Now
	u.d.Listen = &fakeListen{}
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.cam.lastMove = time.Now()
	shoot(t, u, 1280, 800, "camera-ptz")
	u.cam.listening = true
	shoot(t, u, 1280, 800, "camera-listening")
	u.openSavePreset()
	shoot(t, u, 1280, 800, "camera-save-position")
}
