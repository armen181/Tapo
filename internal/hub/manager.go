package hub

import (
	"sync"

	"github.com/armen181/Tapo/internal/tapo"
)

// Manager keeps one hub per camera.
type Manager struct {
	mu     sync.Mutex
	hubs   map[string]*Hub
	newHub func(d tapo.Device) *Hub
	closed bool
}

// NewManager returns a manager that creates hubs with newHub on first use.
func NewManager(newHub func(d tapo.Device) *Hub) *Manager {
	return &Manager{hubs: map[string]*Hub{}, newHub: newHub}
}

// Hub returns the camera's hub, creating it if needed.
func (m *Manager) Hub(d tapo.Device) *Hub {
	m.mu.Lock()
	defer m.mu.Unlock()
	if h, ok := m.hubs[d.DeviceID]; ok {
		return h
	}
	h := m.newHub(d)
	if m.closed {
		h.Close() // signed out meanwhile: a hub that never streams
		return h
	}
	m.hubs[d.DeviceID] = h
	return h
}

// Close stops every hub and waits until their relay sessions are closed.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closed = true
	hubs := make([]*Hub, 0, len(m.hubs))
	for _, h := range m.hubs {
		hubs = append(hubs, h)
	}
	m.mu.Unlock()
	var wg sync.WaitGroup
	for _, h := range hubs {
		wg.Add(1)
		go func() { defer wg.Done(); h.Close() }()
	}
	wg.Wait()
}
