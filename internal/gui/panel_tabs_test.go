package gui

import (
	"slices"
	"testing"
	"time"

	"gioui.org/io/key"
)

func TestPanel_RestartUsesDangerDialog(t *testing.T) {
	u, a, _, ctl := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	u.askRestart()
	if u.dlg.d == nil || !u.dlg.d.Danger || u.dlg.d.Confirm != "Restart" {
		t.Fatalf("dialog %+v", u.dlg.d)
	}
	var x routed
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	x.key(key.NameReturn, 0) // the default is Cancel
	x.frame(u, 1280, 800)
	u.Drain()
	if u.dlg.d != nil || len(ctl.log()) != 0 {
		t.Fatalf("Enter: open %v calls %v", u.dlg.d != nil, ctl.log())
	}
	u.askRestart()
	u.confirmDialog()
	u.Drain()
	if got := ctl.log(); len(got) != 1 || got[0] != "reboot "+a.cams[0].DeviceID {
		t.Fatalf("calls %v", got)
	}
}

func TestPanel_SavePositionDialog(t *testing.T) {
	u, _, _, ctl, _ := ptzUI(t)
	u.openSavePreset()
	if u.dlg.d == nil || u.dlg.d.Body == nil {
		t.Fatal("no dialog with a name field")
	}
	var x routed
	for i := 0; i < 3; i++ { // focus lands, then the next frame knows it
		x.frame(u, 1280, 800)
	}
	if !u.typing {
		t.Fatal("the name field must take the focus (and turn single-key shortcuts off)")
	}
	u.cam.presetName.SetText("gate")
	u.confirmDialog()
	u.Drain()
	if got := ctl.log(); !slices.Contains(got, "save gate") {
		t.Fatalf("calls %v", got)
	}
}

func TestPanel_SaveEmptyNameRefused(t *testing.T) {
	u, _, _, ctl, _ := ptzUI(t)
	u.openSavePreset()
	u.confirmDialog()
	u.Drain()
	if slices.ContainsFunc(ctl.log(), func(s string) bool { return len(s) > 4 && s[:4] == "save" }) || u.toast == "" {
		t.Fatalf("an empty name was saved (calls %v, toast %q)", ctl.log(), u.toast)
	}
}

func TestPanel_EventsTabLoadsThisCamera(t *testing.T) {
	u, a, fe := eventsUI(t, 6)
	u.OpenCamera(a.cams[0].DeviceID)
	frame(u, 1280, 800)
	u.togglePanel()
	u.setPanelTab(tabEvents)
	u.Drain()
	frame(u, 1280, 800)
	if l := fe.lists[len(fe.lists)-1]; len(l) != 1 || l[0] != a.cams[0].DeviceID {
		t.Fatalf("listed %v, want only this camera", l)
	}
	if len(u.cam.ev.items) == 0 {
		t.Fatal("no events shown")
	}
	u.openCamEvent(u.cam.ev.items[0])
	if u.ev.e.ID != u.cam.ev.items[0].ID {
		t.Fatalf("opened %s", u.ev.e.ID)
	}
}

func TestPanel_EventsTabReloadsForAnotherCamera(t *testing.T) {
	u, a, fe := eventsUI(t, 6)
	u.OpenCamera(a.cams[1].DeviceID)
	frame(u, 1280, 800)
	u.togglePanel()
	u.setPanelTab(tabEvents)
	u.Drain()
	frame(u, 1280, 800)
	u.switchCamera(a.cams[2].DeviceID)
	frame(u, 1280, 800)
	u.Drain()
	if l := fe.lists[len(fe.lists)-1]; len(l) != 1 || l[0] != a.cams[2].DeviceID {
		t.Fatalf("after switching camera listed %v", l)
	}
}

func TestPanel_PTZTabHiddenWhenFixed(t *testing.T) {
	u, a, _, _ := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	if got := u.panelTabs(); slices.Contains(got, tabPTZ) {
		t.Fatalf("tabs %v for a camera that can't move", got)
	}
	v, _, _, _, _ := ptzUI(t)
	if got := v.panelTabs(); !slices.Contains(got, tabPTZ) {
		t.Fatalf("tabs %v for a pan/tilt camera", got)
	}
}

func TestPanel_PadHoldMoves(t *testing.T) {
	u, _, _, ctl, c := ptzUI(t)
	frame(u, 1280, 800)
	u.togglePanel()
	u.setPanelTab(tabPTZ)
	u.ptzUpdate(dirLeft, true) // the pad shares the arrows' press-and-hold logic
	for i := 0; i < 3; i++ {
		frame(u, 1280, 800)
		u.Drain()
		c.advance(100 * time.Millisecond)
	}
	u.ptzUpdate(dirLeft, false)
	u.Drain()
	if got := ctl.moveLog(); len(got) < 2 || got[0] != "move -10,0" || got[len(got)-1] != "stop" {
		t.Fatalf("moves %v", got)
	}
}
