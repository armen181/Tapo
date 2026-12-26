package gui

import (
	"image/color"
	"testing"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func TestInfoRows(t *testing.T) {
	d := tapo.Device{DeviceID: "8021", Alias: "Padest", Model: "C100", FwVersion: "1.6.4", HwVersion: "4.0", MAC: "AA-BB"}
	f := &fakeFeed{frame: testPicture(1280, 720, color.RGBA{1, 2, 3, 255}), fps: 15, status: video.Status{State: video.Playing}}
	rows := infoRows(d, f, relay.QualityHD)
	got := map[string]string{}
	for _, r := range rows {
		got[r.Label] = r.Value
	}
	if _, ok := got["IP"]; ok {
		t.Fatal("IP row shown without an IP")
	}
	for label, want := range map[string]string{
		"Name": "Padest", "Model": "C100", "Firmware": "1.6.4", "Hardware": "4.0",
		"MAC": "AA-BB", "Device ID": "8021", "Stream": "1280×720 · 15 fps · HD",
	} {
		if got[label] != want {
			t.Errorf("%s = %q, want %q", label, got[label], want)
		}
	}
	if s := infoRows(d, &fakeFeed{}, relay.QualitySD); s[len(s)-1].Value != "—" {
		t.Fatalf("no picture: Stream = %q", s[len(s)-1].Value)
	}
	d.IP = "192.168.1.20"
	found := false
	for _, r := range infoRows(d, f, relay.QualitySD) {
		found = found || (r.Label == "IP" && r.Value == "192.168.1.20")
	}
	if !found {
		t.Fatal("IP row missing")
	}
}

func TestPanel_EscClosesSheetFirst(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	frame(u, 500, 700) // narrow: the inspector is a bottom sheet
	u.togglePanel()
	frame(u, 500, 700)
	u.escape()
	if u.cam.panelOpen || u.Screen() != ScreenCamera {
		t.Fatalf("panel %v screen %v", u.cam.panelOpen, u.Screen())
	}
}

func TestScreens_InfoMedium(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[0].DeviceID)
	u.OpenCamera(a.cams[0].DeviceID)
	f.frame, f.status, f.fps = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}, 15
	u.cam.panelInit, u.cam.panelOpen, u.cam.panelTab = true, true, tabInfo
	u.cam.panelSheet = sheetState{on: true, wasOn: true, f: fade{on: true}}
	shoot(t, u, 800, 600, "camera-sheet-800")
}

func TestInfoRows_NotPlaying(t *testing.T) {
	f := &fakeFeed{frame: testPicture(1280, 720, color.RGBA{1, 2, 3, 255}), fps: 15, status: video.Status{State: video.Connecting}}
	rows := infoRows(tapo.Device{DeviceID: "D1"}, f, relay.QualitySD)
	if got := rows[len(rows)-1].Value; got != "—" {
		t.Fatalf("Stream = %q while connecting (an old frame's size), want —", got)
	}
}
