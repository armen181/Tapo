package tapo

import (
	"strings"
	"testing"
)

func findFixture() []Device {
	return []Device{
		{DeviceID: "D1", DeviceType: "SMART.IPCAMERA", Model: "C200", Alias: "Front Door"},
		{DeviceID: "D2", DeviceType: "SMART.IPCAMERA", Model: "C210", Alias: "Garage"},
		{DeviceID: "D3", DeviceType: "SMART.IPCAMERA", Model: "C310", Alias: "Back Door"},
		{DeviceID: "D4", DeviceType: "HOMEWIFISYSTEM", Model: "Deco X20", Alias: "Deco Hall"},
	}
}

func TestFindCamera(t *testing.T) {
	devs := findFixture()
	for q, want := range map[string]string{
		"D2":         "D2", // exact id
		"d3":         "D3", // id, case-insensitive
		"front door": "D1", // name, case-insensitive
		"front-door": "D1", // slug
		"gar":        "D2", // unique substring
	} {
		d, err := FindCamera(devs, q)
		if err != nil || d.DeviceID != want {
			t.Errorf("FindCamera(%q) = %q, %v; want %s", q, d.DeviceID, err, want)
		}
	}
}

func TestFindCamera_Ambiguous(t *testing.T) {
	_, err := FindCamera(findFixture(), "door")
	if err == nil || !strings.Contains(err.Error(), "Front Door") || !strings.Contains(err.Error(), "Back Door") {
		t.Fatalf("err = %v, want both door cameras named", err)
	}
}

func TestFindCamera_NotFound(t *testing.T) {
	_, err := FindCamera(findFixture(), "zzz")
	if err == nil || !strings.Contains(err.Error(), "Garage") {
		t.Fatalf("err = %v, want the available cameras listed", err)
	}
}

func TestFindCamera_IgnoresNonCameras(t *testing.T) {
	if d, err := FindCamera(findFixture(), "Deco Hall"); err == nil {
		t.Fatalf("matched non-camera %+v", d)
	}
	if d, err := FindCamera(findFixture(), "D4"); err == nil {
		t.Fatalf("matched non-camera by id %+v", d)
	}
}
