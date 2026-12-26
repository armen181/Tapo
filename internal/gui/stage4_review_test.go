package gui

import (
	"image/color"
	"slices"
	"sync"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func arrowAt(t *testing.T) (*UI, *fakeControls, *routed, f32.Point, *clock) {
	t.Helper()
	u, _, feeds, ctl, c := ptzUI(t)
	f := feeds.feed(u.cameraID)
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.cam.pad = true // the pan & tilt pad over the video (P)
	u.pointerMoved()
	x := &routed{}
	x.frame(u, 1280, 800)
	r := u.cam.arrowRects[dirRight]
	p := r.Min.Add(r.Size().Div(2)).Add(u.cam.videoRect.Min)
	return u, ctl, x, f32.Pt(float32(p.X), float32(p.Y)), c
}

func TestPTZ_HoldStillKeepsMoving(t *testing.T) {
	u, ctl, x, pt, c := arrowAt(t)
	x.send(pointer.Press, pt, pointer.ButtonPrimary)
	for i := 0; i < 50; i++ { // held still for 5 s: no pointer movement
		x.frame(u, 1280, 800)
		u.Drain()
		c.advance(100 * time.Millisecond)
	}
	held := len(ctl.moveLog())
	if held < 10 {
		t.Fatalf("held 5 s: %d moves, want ~13 (the arrows must stay while held)", held)
	}
	x.send(pointer.Release, pt, 0)
	for i := 0; i < 2; i++ {
		x.frame(u, 1280, 800)
		u.Drain()
		c.advance(100 * time.Millisecond)
	}
	x.send(pointer.Move, pt.Add(f32.Pt(3, 0)), 0)
	for i := 0; i < 3; i++ {
		x.frame(u, 1280, 800)
		u.Drain()
		c.advance(100 * time.Millisecond)
	}
	got := ctl.moveLog()
	if len(got) != held+1 || got[held] != "stop" {
		t.Fatalf("after release: %v, want exactly one stop and no more moves", got[held:])
	}
}

func TestPTZ_TapInOneFrame(t *testing.T) {
	u, ctl, x, pt, _ := arrowAt(t)
	x.click(pt) // press and release before the next frame (touchpad tap)
	for i := 0; i < 3; i++ {
		x.frame(u, 1280, 800)
		u.Drain()
	}
	if got := ctl.moveLog(); !slices.Equal(got, []string{"move 10,0", "stop"}) {
		t.Fatalf("tap: %v, want one step", got)
	}
}

func TestPTZ_NoBacklogWhenSlow(t *testing.T) {
	u, _, _, ctl, c := ptzUI(t)
	ctl.block = make(chan struct{}) // the cloud doesn't answer yet
	for i := 0; i < 10; i++ {       // held 4 s while the first move is still on its way
		u.ptzUpdate(dirRight, true)
		c.advance(400 * time.Millisecond)
	}
	u.ptzUpdate(dirRight, false)
	close(ctl.block)
	u.Drain()
	if n := len(ctl.moveLog()); n > 3 {
		t.Fatalf("%d commands queued while the cloud was slow: %v (moves must not pile up)", n, ctl.moveLog())
	}
}

func TestDialogs_BlockClicks(t *testing.T) {
	for name, open := range map[string]func(u *UI){
		"restart": func(u *UI) { u.askRestart() },
		"save":    func(u *UI) { u.openSavePreset() },
	} {
		u, ctl, x, pt, _ := arrowAt(t)
		open(u)
		x.frame(u, 1280, 800)
		x.send(pointer.Press, pt, pointer.ButtonPrimary)
		x.frame(u, 1280, 800)
		x.send(pointer.Release, pt, 0)
		x.frame(u, 1280, 800)
		x.frame(u, 1280, 800)
		u.Drain()
		if got := ctl.moveLog(); len(got) != 0 {
			t.Errorf("%s dialog: a click on its backdrop reached the arrow underneath: %v", name, got)
		}
	}
}

func TestPanel_OpensOnRememberedTab(t *testing.T) {
	u, a, _, _ := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	frame(u, 1280, 800)
	u.togglePanel()
	u.setPanelTab(tabInfo)
	u.togglePanel()
	u.togglePanel()
	if !u.cam.panelOpen || u.cam.panelTab != tabInfo {
		t.Fatalf("open %v tab %d: the panel reopens on the tab it had", u.cam.panelOpen, u.cam.panelTab)
	}
}

// blockingListen's Start waits for a gate (opening the sound device).
type blockingListen struct {
	fakeListen
	gate   chan struct{}
	active bool
	amu    sync.Mutex
}

func (l *blockingListen) Start(d tapo.Device, q relay.Quality) error {
	<-l.gate
	l.amu.Lock()
	l.active = true
	l.amu.Unlock()
	return l.fakeListen.Start(d, q)
}
func (l *blockingListen) Stop() {
	l.amu.Lock()
	l.active = false
	l.amu.Unlock()
	l.fakeListen.Stop()
}
func (l *blockingListen) Active() bool { l.amu.Lock(); defer l.amu.Unlock(); return l.active }

func TestListen_StopWhileStarting(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	l := &blockingListen{gate: make(chan struct{})}
	u.d.Listen = l
	u.OpenCamera(a.cams[0].DeviceID)
	u.toggleListen()
	u.switchCamera(a.cams[1].DeviceID) // before Start finished
	close(l.gate)
	u.Drain()
	if got := l.log(); len(got) != 2 || got[0] != "start "+a.cams[0].DeviceID+" HD" || got[1] != "stop" || l.Active() {
		t.Fatalf("calls %v active %v: the stop must come after the start", got, l.Active())
	}
}

func TestListen_FollowsListener(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	l := &blockingListen{gate: make(chan struct{})}
	close(l.gate)
	u.d.Listen = l
	u.OpenCamera(a.cams[0].DeviceID)
	u.toggleListen()
	u.Drain()
	l.Stop() // the stream gave up (camera went offline)
	frame(u, 1280, 800)
	if u.cam.listening {
		t.Fatal("the button still shows listening after the sound stopped")
	}
}

func TestListen_VolumeAppliedInOrder(t *testing.T) {
	u, _, l := listenUI(t)
	for _, v := range []float64{0.1, 0.5, 0.9, 0.3} {
		u.setVolume(v)
	}
	if l.volume != 0.3 {
		t.Fatalf("volume %v, want the last value 0.3", l.volume)
	}
}
