package gui

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/armen181/Tapo/internal/tapo"
)

type scriptedControls struct {
	*fakeControls
	mu    sync.Mutex
	fails []bool // per call, in order
	n     int
}

func (c *scriptedControls) next() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	f := c.fails[c.n]
	c.n++
	if f {
		return errors.New("network")
	}
	return nil
}
func (c *scriptedControls) SetNight(_ context.Context, _ tapo.Device, _ string) error {
	return c.next()
}
func (c *scriptedControls) SetLED(_ context.Context, _ tapo.Device, _ bool) error { return c.next() }

func TestReview_RevertThreeWay(t *testing.T) {
	u, a, _, base := controlsUI(t)
	sc := &scriptedControls{fakeControls: base, fails: []bool{true, false}}
	u.d.Controls = func() Controls { return sc }
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	// camera: auto. Click On (fails), then Off (works): camera is now "off".
	u.setNight("on")
	u.setNight("off")
	u.Drain()
	if got := u.cam.ctl.st.Night; got != "off" {
		t.Errorf("UI shows night %q, camera has \"off\"", got)
	}
}

func TestReview_RevertDoubleFail(t *testing.T) {
	u, a, _, base := controlsUI(t)
	sc := &scriptedControls{fakeControls: base, fails: []bool{true, true}}
	u.d.Controls = func() Controls { return sc }
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	// camera LED on; double-click the switch while the network is down.
	u.toggleLED()
	u.toggleLED()
	u.Drain()
	if !u.cam.ctl.st.LED {
		t.Errorf("UI shows LED off, camera still has it on (both changes failed)")
	}
}
