package hub

import (
	"testing"

	"github.com/armen181/Tapo/internal/tapo"
)

func TestManager_OneHubPerDevice(t *testing.T) {
	f := newFakeRelay()
	m := NewManager(func(tapo.Device) *Hub { return New(f.config()) })
	defer m.Close()
	a, b := tapo.Device{DeviceID: "A"}, tapo.Device{DeviceID: "B"}
	if m.Hub(a) != m.Hub(a) {
		t.Fatal("two hubs for the same device")
	}
	if m.Hub(a) == m.Hub(b) {
		t.Fatal("devices share a hub")
	}
}

func TestManager_CloseStopsAll(t *testing.T) {
	fa, fb := newFakeRelay(), newFakeRelay()
	m := NewManager(func(d tapo.Device) *Hub {
		if d.DeviceID == "A" {
			return New(fa.config())
		}
		return New(fb.config())
	})
	va := m.Hub(tapo.Device{DeviceID: "A"}).Subscribe()
	vb := m.Hub(tapo.Device{DeviceID: "B"}).Subscribe()
	upA, upB := fa.waitDial(t), fb.waitDial(t)
	m.Close()
	if !upA.closed.Load() || !upB.closed.Load() {
		t.Fatalf("upstreams closed: A=%v B=%v", upA.closed.Load(), upB.closed.Load())
	}
	waitClosed(t, va)
	waitClosed(t, vb)
}
