package gui

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"tapo-go/internal/tapo"
)

type fakeAlerts struct {
	mu    sync.Mutex
	calls []string
	onNew func([]tapo.Event)
}

func (a *fakeAlerts) Start(onNew func([]tapo.Event)) {
	a.mu.Lock()
	a.calls, a.onNew = append(a.calls, "start"), onNew
	a.mu.Unlock()
}
func (a *fakeAlerts) Stop() { a.mu.Lock(); a.calls = append(a.calls, "stop"); a.mu.Unlock() }

type sent struct {
	title, body string
	onClick     func()
}

func alertsUI(t *testing.T) (*UI, *fakeAccount, *fakeAlerts, *[]sent, *int) {
	t.Helper()
	a := newFakeAccount(10)
	a.restoreErr = nil
	u, _ := newTestUI(t, a)
	al := &fakeAlerts{}
	var notes []sent
	var mu sync.Mutex
	raised := 0
	u.d.Alerts = al
	u.d.Notify = func(title, body string, onClick func()) error {
		mu.Lock()
		notes = append(notes, sent{title, body, onClick})
		mu.Unlock()
		return nil
	}
	u.d.Raise = func() { raised++ }
	u.d.Events = func() Events { return &fakeEvents{} }
	u.Start()
	u.Drain()
	return u, a, al, &notes, &raised
}

func evAt(id, cam, name string, kinds ...string) tapo.Event {
	return tapo.Event{ID: id, DeviceID: cam, Camera: name, Kinds: kinds, Time: time.Date(2026, 12, 25, 21, 36, 0, 0, time.Local)}
}

func TestAlerts_StartStopWithSignIn(t *testing.T) {
	u, _, al, _, _ := alertsUI(t)
	u.SignOut()
	u.Drain()
	if !slices.Equal(al.calls, []string{"start", "stop"}) {
		t.Fatalf("calls %v: alerts run while signed in", al.calls)
	}
}

func TestAlerts_NotifiesEnabledCamerasOnly(t *testing.T) {
	u, a, al, notes, _ := alertsUI(t)
	u.d.Settings.SetAlert(a.cams[8].DeviceID, false) // mejtex: alerts off
	al.onNew([]tapo.Event{evAt("1", a.cams[0].DeviceID, "Padest", "MOTION", "PD"), evAt("2", a.cams[8].DeviceID, "mejtex", "MOTION")})
	u.Drain()
	if len(*notes) != 1 || (*notes)[0].title != "Person at Padest" || (*notes)[0].body != "21:36" || u.newEvents != 1 {
		t.Fatalf("notes %+v badge %d", *notes, u.newEvents)
	}
}

func TestAlerts_ManyBecomeOne(t *testing.T) {
	u, a, al, notes, _ := alertsUI(t)
	al.onNew([]tapo.Event{evAt("1", a.cams[0].DeviceID, "Padest", "MOTION"), evAt("2", a.cams[1].DeviceID, "ners", "MOTION"), evAt("3", a.cams[0].DeviceID, "Padest", "MOTION")})
	u.Drain()
	if len(*notes) != 1 || (*notes)[0].title != "3 new events" || !strings.Contains((*notes)[0].body, "Padest") || !strings.Contains((*notes)[0].body, "ners") || u.newEvents != 3 {
		t.Fatalf("notes %+v badge %d", *notes, u.newEvents)
	}
}

func TestAlerts_ClickOpensEvent(t *testing.T) {
	u, a, al, notes, raised := alertsUI(t)
	e := evAt("1", a.cams[0].DeviceID, "Padest", "MOTION")
	al.onNew([]tapo.Event{e})
	u.Drain()
	(*notes)[0].onClick() // from the notification tool's goroutine
	u.Drain()
	if u.Screen() != ScreenEvent || u.ev.e.ID != "1" || *raised != 1 {
		t.Fatalf("screen %v event %q raised %d", u.Screen(), u.ev.e.ID, *raised)
	}
}

func TestAlerts_WhileOnEventsScreen(t *testing.T) {
	u, a, al, _, _ := alertsUI(t)
	u.ShowEvents()
	u.Drain()
	al.onNew([]tapo.Event{evAt("1", a.cams[0].DeviceID, "Padest", "MOTION")})
	u.Drain()
	if u.newEvents != 0 {
		t.Fatalf("badge %d while the Events screen is open (it reloads instead)", u.newEvents)
	}
}

func TestControls_AlertsSwitchSaved(t *testing.T) {
	u, a, _, _ := controlsUI(t)
	u.OpenCamera(a.cams[0].DeviceID)
	u.Drain()
	u.toggleAlerts()
	u.Drain()
	if LoadSettings(u.d.Settings.path).AlertOn(a.cams[0].DeviceID) {
		t.Fatal("alerts still on after switching them off")
	}
	if !LoadSettings(u.d.Settings.path).AlertOn(a.cams[1].DeviceID) {
		t.Fatal("other cameras' alerts changed")
	}
}
