package gui

import (
	"image/color"
	"testing"

	"gioui.org/unit"

	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
	"tapo-go/internal/video"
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

func TestInfo_EscClosesFirst(t *testing.T) {
	u, a, _ := signedInUI(t, 4)
	u.OpenCamera(a.cams[0].DeviceID)
	u.cam.infoOpen = true
	u.escape()
	if u.cam.infoOpen || u.Screen() != ScreenCamera {
		t.Fatalf("info %v screen %v", u.cam.infoOpen, u.Screen())
	}
}

func TestInfoBeside(t *testing.T) {
	for w, want := range map[float32]bool{400: false, 700: false, 999: false, 1000: true, 1600: true} {
		if got := infoBeside(unit.Dp(w)); got != want {
			t.Errorf("infoBeside(%v) = %v, want %v", w, got, want)
		}
	}
}

func TestScreens_InfoMedium(t *testing.T) {
	u, a, feeds := signedInUI(t, 4)
	f := feeds.feed(a.cams[0].DeviceID)
	u.OpenCamera(a.cams[0].DeviceID)
	f.frame, f.status, f.fps = testPicture(1280, 720, color.RGBA{40, 140, 200, 255}), video.Status{State: video.Playing}, 15
	u.cam.infoOpen = true
	shoot(t, u, 800, 600, "camera-info-800")
}

func TestInfoRows_NotPlaying(t *testing.T) {
	f := &fakeFeed{frame: testPicture(1280, 720, color.RGBA{1, 2, 3, 255}), fps: 15, status: video.Status{State: video.Connecting}}
	rows := infoRows(tapo.Device{DeviceID: "D1"}, f, relay.QualitySD)
	if got := rows[len(rows)-1].Value; got != "—" {
		t.Fatalf("Stream = %q while connecting (an old frame's size), want —", got)
	}
}
