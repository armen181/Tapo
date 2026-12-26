package gui

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	"github.com/armen181/Tapo/internal/camctl"
	"github.com/armen181/Tapo/internal/video"
)

func controlsUI(t *testing.T) (*UI, *fakeAccount, *fakeFeeds, *fakeControls) {
	t.Helper()
	u, a, feeds := signedInUI(t, 10)
	ctl := newFakeControls()
	u.d.Controls = func() Controls { return ctl }
	return u, a, feeds, ctl
}

func TestControls_LoadsOnEnter(t *testing.T) {
	u, a, _, ctl := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	u.switchCamera(a.cams[1].DeviceID)
	u.Drain()
	if ctl.statusN[a.cams[0].DeviceID] != 1 || ctl.statusN[a.cams[1].DeviceID] != 1 {
		t.Fatalf("status loads %v", ctl.statusN)
	}
	if !u.cam.ctl.st.LED || u.cam.ctl.id != a.cams[1].DeviceID {
		t.Fatalf("status for %q: %+v", u.cam.ctl.id, u.cam.ctl.st)
	}
}

func TestControls_SwitchOptimistic(t *testing.T) {
	u, a, _, ctl := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	ctl.block = make(chan struct{})
	u.toggleLED()
	if u.cam.ctl.st.LED {
		t.Fatal("the switch didn't flip at once")
	}
	close(ctl.block)
	u.Drain()
	if got := ctl.log(); len(got) != 1 || got[0] != "led "+a.cams[0].DeviceID+" off" {
		t.Fatalf("calls %v", got)
	}
}

func TestControls_SwitchRevertsOnError(t *testing.T) {
	u, a, _, ctl := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	ctl.failSet = errors.New("camera busy")
	u.togglePrivacy()
	if !u.cam.ctl.st.Privacy {
		t.Fatal("the switch didn't flip at once")
	}
	u.Drain()
	if u.cam.ctl.st.Privacy || !strings.Contains(u.toast, "Couldn't change Privacy mode") || !strings.Contains(u.toast, "camera busy") {
		t.Fatalf("privacy %v toast %q: must return to the camera's state with a message", u.cam.ctl.st.Privacy, u.toast)
	}
}

func TestControls_MotionAndNight(t *testing.T) {
	u, a, _, ctl := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	u.setSensitivity("high")
	u.setNight("on")
	u.Drain()
	if got := ctl.log(); len(got) != 2 || got[0] != "motion on high" || got[1] != "night on" {
		t.Fatalf("calls %v", got)
	}
}

func TestControls_RestartConfirms(t *testing.T) {
	u, a, _, ctl := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	u.askRestart()
	if u.dlg.d == nil {
		t.Fatal("no confirmation")
	}
	u.escape() // Esc cancels the dialog first
	if u.dlg.d != nil || u.Screen() != ScreenCamera {
		t.Fatalf("Esc: dialog %v screen %v", u.dlg.d != nil, u.Screen())
	}
	u.Drain()
	if len(ctl.log()) != 0 {
		t.Fatal("restarted without confirmation")
	}
	u.askRestart()
	u.confirmDialog()
	u.Drain()
	if got := ctl.log(); len(got) != 1 || got[0] != "reboot "+a.cams[0].DeviceID {
		t.Fatalf("calls %v", got)
	}
}

func TestInfoRows_WiFiSD(t *testing.T) {
	st := camctl.Status{WiFiSSID: "TEAM-5", WiFiDBm: -71, SD: "ok", SDFree: "12.3GB", Known: map[string]bool{"wifi": true, "sd": true}}
	rows := statusRows(st)
	if len(rows) != 2 || rows[0] != (infoRow{"Wi-Fi", "TEAM-5 · -71 dBm"}) || rows[1] != (infoRow{"SD card", "OK · 12.3GB free"}) {
		t.Fatalf("rows %v", rows)
	}
	if rows := statusRows(camctl.Status{SD: "none", Known: map[string]bool{"sd": true}}); len(rows) != 1 || rows[0].Value != "No card" {
		t.Fatalf("no card: %v", rows)
	}
	if rows := statusRows(camctl.Status{}); len(rows) != 0 {
		t.Fatalf("unknown status: %v", rows)
	}
}

func TestScreens_ControlsTab(t *testing.T) {
	u, a, feeds, _ := controlsUI(t)
	f := feeds.feed(a.cams[0].DeviceID)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	f.frame, f.status = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}
	u.cam.panelInit, u.cam.panelOpen, u.cam.panelTab = true, true, tabControls
	u.cam.panelSheet = sheetState{on: true, wasOn: true, f: fade{on: true}}
	shoot(t, u, 1280, 800, "camera-controls")
	shoot(t, u, 400, 700, "camera-controls-400")
	u.askRestart()
	shoot(t, u, 1280, 800, "camera-restart-confirm")
	u.closeDialog()
	u.cam.panelTab = tabInfo
	shoot(t, u, 1280, 800, "camera-info-status")
}
