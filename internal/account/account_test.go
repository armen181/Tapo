package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
)

type memKeyring struct {
	mu      sync.Mutex
	m       map[string]string
	failSet bool
}

func newMem() *memKeyring { return &memKeyring{m: map[string]string{}} }

func (k *memKeyring) Get(s, u string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[s+"/"+u]
	if !ok {
		return "", store.ErrNotFound
	}
	return v, nil
}

func (k *memKeyring) Set(s, u, v string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.failSet {
		return errors.New("no keychain service")
	}
	k.m[s+"/"+u] = v
	return nil
}

func (k *memKeyring) Delete(s, u string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, ok := k.m[s+"/"+u]; !ok {
		return store.ErrNotFound
	}
	delete(k.m, s+"/"+u)
	return nil
}

// fakeCloud answers login and the device list; the password is "pw".
func fakeCloud(t *testing.T) *tapo.Client {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		var out any
		switch r.URL.Path {
		case "/api/v2/account/getAccountStatusAndUrl":
			out = map[string]any{"error_code": 0, "result": map[string]any{"accountApiUrl": srv.URL}}
		case "/api/v2/account/login":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["cloudPassword"] != "pw" {
				out = map[string]any{"error_code": -20601, "msg": "wrong password"}
				break
			}
			out = map[string]any{"error_code": 0, "result": map[string]any{"token": "tok", "appServerUrlV2": srv.URL}}
		case "/api/v2/common/getDeviceListByPage":
			out = map[string]any{"error_code": 0, "result": map[string]any{"deviceList": []any{
				map[string]any{"deviceId": "D1", "deviceType": "SMART.IPCAMERA", "deviceModel": "C200", "alias": "Front Door"},
				map[string]any{"deviceId": "D2", "deviceType": "HOMEWIFISYSTEM", "deviceModel": "Deco X20", "alias": "Deco"},
			}}}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return &tapo.Client{HTTP: srv.Client(), LoginBase: srv.URL}
}

func newAccount(t *testing.T, kr *memKeyring) *Account {
	c := fakeCloud(t)
	a := New(c, store.NewWith(kr), ManagerOptions{HTTP: c.HTTP})
	t.Cleanup(a.Close)
	return a
}

var frontDoor = tapo.Device{DeviceID: "D1", DeviceType: "SMART.IPCAMERA", Model: "C200", Alias: "Front Door"}

func TestAccount_SignedOut(t *testing.T) {
	a := newAccount(t, newMem())
	if a.Status().SignedIn || len(a.Devices()) != 0 || len(a.Cameras()) != 0 || a.Hub(frontDoor) != nil {
		t.Fatalf("status %+v devices %v", a.Status(), a.Devices())
	}
	if err := a.Restore(context.Background()); !errors.Is(err, store.ErrSignedOut) {
		t.Fatalf("Restore = %v", err)
	}
}

func TestAccount_SignIn(t *testing.T) {
	a := newAccount(t, newMem())
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	if st := a.Status(); st != (Status{SignedIn: true, Email: "me@x", Saved: true}) {
		t.Fatalf("status %+v", st)
	}
	if len(a.Devices()) != 2 || len(a.Cameras()) != 1 || a.Cameras()[0].DeviceID != "D1" {
		t.Fatalf("devices %v cameras %v", a.Devices(), a.Cameras())
	}
	h := a.Hub(frontDoor)
	if h == nil || a.Hub(frontDoor) != h {
		t.Fatal("Hub must be non-nil and stable per device")
	}
}

func TestAccount_SignInWrongPassword(t *testing.T) {
	a := newAccount(t, newMem())
	err := a.SignIn(context.Background(), "me@x", "bad", true)
	if err == nil || !strings.Contains(err.Error(), "wrong password") || a.Status().SignedIn {
		t.Fatalf("err %v status %+v", err, a.Status())
	}
}

func TestAccount_SignInWithoutKeychain(t *testing.T) {
	kr := newMem()
	kr.failSet = true
	a := newAccount(t, kr)
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	if st := a.Status(); !st.SignedIn || st.Saved {
		t.Fatalf("status %+v, want signed in but not saved", st)
	}
}

func TestAccount_RestoreFromKeychain(t *testing.T) {
	kr := newMem()
	if err := newAccount(t, kr).SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	b := newAccount(t, kr)
	if err := b.Restore(context.Background()); err != nil || !b.Status().SignedIn || len(b.Cameras()) != 1 {
		t.Fatalf("Restore = %v, status %+v", err, b.Status())
	}
}

func TestAccount_SignOut(t *testing.T) {
	kr := newMem()
	a := newAccount(t, kr)
	_ = a.SignIn(context.Background(), "me@x", "pw", true)
	if err := a.SignOut(); err != nil {
		t.Fatal(err)
	}
	if a.Status().SignedIn || a.Hub(frontDoor) != nil || len(a.Devices()) != 0 {
		t.Fatalf("still signed in: %+v", a.Status())
	}
	if _, ok := kr.m[store.Service+"/session"]; ok {
		t.Fatal("session still in the keychain")
	}
	if err := newAccount(t, kr).Restore(context.Background()); !errors.Is(err, store.ErrSignedOut) {
		t.Fatalf("Restore after sign-out = %v", err)
	}
}

// controlledCloud is a fake cloud whose device list can fail or block.
type controlledCloud struct {
	srv      *httptest.Server
	mu       sync.Mutex
	down     bool          // device list: connection-level failure
	extra    bool          // device list: includes a second camera
	slow     time.Duration // device list: delay
	slowOnce bool
	logins   int    // login calls; each gives a new token tok<N>
	lists    int    // device-list calls
	expired  string // device list rejects this token as expired
	failCode int    // device list answers this (non-auth) cloud error

	loginDown bool          // logging in fails like a network error
	loginGate chan struct{} // logging in waits for this (nil: it doesn't)…
	loggingIn chan struct{} // …and says here that it does
}

func newControlledCloud(t *testing.T) *controlledCloud {
	cc := &controlledCloud{}
	cc.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v2/account/getAccountStatusAndUrl":
			_ = json.NewEncoder(w).Encode(map[string]any{"error_code": 0, "result": map[string]any{"accountApiUrl": cc.srv.URL}})
		case "/api/v2/account/login":
			cc.mu.Lock()
			down, gate, started := cc.loginDown, cc.loginGate, cc.loggingIn
			cc.mu.Unlock()
			if down {
				hj, _ := w.(http.Hijacker)
				conn, _, _ := hj.Hijack()
				conn.Close()
				return
			}
			if gate != nil {
				close(started)
				<-gate
			}
			cc.mu.Lock()
			cc.logins++
			tok := fmt.Sprintf("tok%d", cc.logins)
			cc.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"error_code": 0, "result": map[string]any{"token": tok, "appServerUrlV2": cc.srv.URL}})
		case "/api/v2/common/getDeviceListByPage":
			cc.mu.Lock()
			cc.lists++
			if cc.failCode != 0 {
				code := cc.failCode
				cc.mu.Unlock()
				_ = json.NewEncoder(w).Encode(map[string]any{"error_code": code, "msg": "server busy"})
				return
			}
			if tok := r.URL.Query().Get("token"); tok != "" && tok == cc.expired {
				cc.mu.Unlock()
				_ = json.NewEncoder(w).Encode(map[string]any{"error_code": -20651, "msg": "Token expired"})
				return
			}
			down, slow := cc.down, cc.slow
			if cc.slowOnce {
				cc.slow = 0
			}
			cc.mu.Unlock()
			if down {
				hj, _ := w.(http.Hijacker)
				conn, _, _ := hj.Hijack()
				conn.Close() // looks like a network failure to the client
				return
			}
			time.Sleep(slow)
			list := []any{map[string]any{"deviceId": "D1", "deviceType": "SMART.IPCAMERA", "deviceModel": "C200", "alias": "Front Door"}}
			cc.mu.Lock()
			if cc.extra {
				list = append(list, map[string]any{"deviceId": "D9", "deviceType": "SMART.IPCAMERA", "deviceModel": "C210", "alias": "Garage"})
			}
			cc.mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{"error_code": 0, "result": map[string]any{"deviceList": list}})
		}
	}))
	t.Cleanup(cc.srv.Close)
	return cc
}

func (cc *controlledCloud) account(t *testing.T, kr *memKeyring) *Account {
	c := &tapo.Client{HTTP: cc.srv.Client(), LoginBase: cc.srv.URL}
	a := New(c, store.NewWith(kr), ManagerOptions{HTTP: c.HTTP})
	t.Cleanup(a.Close)
	return a
}

func TestAccount_RestoreOffline(t *testing.T) {
	cc := newControlledCloud(t)
	kr := newMem()
	if err := cc.account(t, kr).SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.down = true
	cc.mu.Unlock()
	err := cc.account(t, kr).Restore(context.Background())
	if !errors.Is(err, ErrOffline) {
		t.Fatalf("Restore with the cloud unreachable = %v, want ErrOffline", err)
	}
}

func TestAccount_SignInNotRemembered(t *testing.T) {
	cc := newControlledCloud(t)
	kr := newMem()
	if err := cc.account(t, kr).SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	a := cc.account(t, kr)
	if err := a.SignIn(context.Background(), "me@x", "pw", false); err != nil || !a.Status().SignedIn {
		t.Fatalf("SignIn = %v, status %+v", err, a.Status())
	}
	if err := cc.account(t, kr).Restore(context.Background()); !errors.Is(err, store.ErrSignedOut) {
		t.Fatalf("next launch after an unremembered sign-in: Restore = %v, want ErrSignedOut", err)
	}
}

func TestAccount_StatusNeverWaits(t *testing.T) {
	cc := newControlledCloud(t)
	a := cc.account(t, newMem())
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.slow, cc.slowOnce = 2*time.Second, true
	cc.mu.Unlock()
	k := a.Keeper()
	go k.Renew(context.Background(), k.Session()) // holds the keeper while the cloud is slow
	time.Sleep(100 * time.Millisecond)
	start := time.Now()
	st := a.Status()
	if d := time.Since(start); d > 100*time.Millisecond || st.Email != "me@x" {
		t.Fatalf("Status took %v (%+v): the UI would freeze during a session renewal", d, st)
	}
}

func TestAccount_HubPerQuality(t *testing.T) {
	a := newAccount(t, newMem())
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	hd, sd := a.HubAt(frontDoor, relay.QualityHD), a.HubAt(frontDoor, relay.QualitySD)
	if hd == nil || sd == nil || hd == sd {
		t.Fatalf("HD %p SD %p: want two different hubs", hd, sd)
	}
	if a.HubAt(frontDoor, relay.QualityHD) != hd || a.Hub(frontDoor) != sd {
		t.Fatal("hubs must be stable; Hub(d) is the SD hub")
	}
}

func TestAccount_Refresh(t *testing.T) {
	cc := newControlledCloud(t)
	a := cc.account(t, newMem())
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.extra = true // a camera was added in the Tapo app
	cc.mu.Unlock()
	if err := a.Refresh(context.Background()); err != nil || len(a.Cameras()) != 2 {
		t.Fatalf("Refresh = %v, cameras %v", err, a.Cameras())
	}
	cc.mu.Lock()
	cc.down = true
	cc.mu.Unlock()
	if err := a.Refresh(context.Background()); err == nil || len(a.Cameras()) != 2 {
		t.Fatalf("Refresh while down = %v, cameras %v (want error, list kept)", err, a.Cameras())
	}
}

func TestAccount_RefreshRenews(t *testing.T) {
	cc := newControlledCloud(t)
	a := cc.account(t, newMem())
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.expired = "tok1" // the session's token runs out
	cc.extra = true
	cc.mu.Unlock()
	if err := a.Refresh(context.Background()); err != nil {
		t.Fatalf("Refresh with an expired token = %v, want it to renew and succeed", err)
	}
	if len(a.Cameras()) != 2 {
		t.Fatalf("cameras %v", a.Cameras())
	}
}

func TestAccount_RestoreOneDeviceListCall(t *testing.T) {
	cc := newControlledCloud(t)
	kr := newMem()
	if err := cc.account(t, kr).SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.lists = 0
	cc.mu.Unlock()
	a := cc.account(t, kr)
	if err := a.Restore(context.Background()); err != nil || len(a.Cameras()) != 1 {
		t.Fatalf("Restore = %v, cameras %v", err, a.Cameras())
	}
	cc.mu.Lock()
	n := cc.lists
	cc.mu.Unlock()
	if n != 1 {
		t.Fatalf("Restore fetched the device list %d times, want 1", n)
	}
}

func TestAccount_RefreshNoReloginOnOtherErrors(t *testing.T) {
	cc := newControlledCloud(t)
	a := cc.account(t, newMem())
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.failCode = -40401 // not an authentication error
	before := cc.logins
	cc.mu.Unlock()
	_ = a.Refresh(context.Background())
	cc.mu.Lock()
	after := cc.logins
	cc.mu.Unlock()
	if after != before {
		t.Fatalf("a non-auth cloud error made Refresh log in again (%d → %d logins)", before, after)
	}
}

func TestAccount_LastEmail(t *testing.T) {
	cc := newControlledCloud(t)
	kr := newMem()
	if got := cc.account(t, kr).LastEmail(); got != "" {
		t.Fatalf("nothing saved: LastEmail %q", got)
	}
	if err := cc.account(t, kr).SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	if got := cc.account(t, kr).LastEmail(); got != "me@x" { // a fresh start, not signed in
		t.Fatalf("LastEmail %q, want the saved account's", got)
	}
}

func TestAccount_Controls(t *testing.T) {
	cc := newControlledCloud(t)
	a := cc.account(t, newMem())
	if a.Controls() != nil {
		t.Fatal("controls while signed out")
	}
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	if a.Controls() == nil {
		t.Fatal("no controls after signing in")
	}
	_ = a.SignOut()
	if a.Controls() != nil {
		t.Fatal("controls after signing out")
	}
}

func TestAccount_Events(t *testing.T) {
	cc := newControlledCloud(t)
	a := cc.account(t, newMem())
	if a.Events() != nil {
		t.Fatal("events while signed out")
	}
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	if a.Events() == nil {
		t.Fatal("no events after signing in")
	}
	_ = a.SignOut()
	if a.Events() != nil {
		t.Fatal("events after signing out")
	}
}

// The saved session expired and the network fails while renewing it: that is
// "offline" (try again), not "signed out".
func TestAccount_RestoreExpiredAndOffline(t *testing.T) {
	cc := newControlledCloud(t)
	kr := newMem()
	if err := cc.account(t, kr).SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	cc.mu.Lock()
	cc.expired, cc.loginDown = "tok1", true
	cc.mu.Unlock()
	err := cc.account(t, kr).Restore(context.Background())
	if !errors.Is(err, ErrOffline) || errors.Is(err, store.ErrSignedOut) {
		t.Fatalf("Restore = %v, want ErrOffline", err)
	}
	cc.mu.Lock()
	cc.loginDown = false
	cc.mu.Unlock()
	if err := cc.account(t, kr).Restore(context.Background()); err != nil {
		t.Fatalf("Restore with the network back = %v", err)
	}
}

// renewingAccount is a signed-in account whose expired session is just being
// renewed: the login waits until finish is called, which returns when the
// renewal is over.
func renewingAccount(t *testing.T, kr *memKeyring) (a *Account, k *store.Keeper, finish func()) {
	t.Helper()
	cc := newControlledCloud(t)
	a = cc.account(t, kr)
	if err := a.SignIn(context.Background(), "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	gate, started := make(chan struct{}), make(chan struct{})
	cc.mu.Lock()
	cc.expired, cc.loginGate, cc.loggingIn = "tok1", gate, started
	cc.mu.Unlock()
	k = a.Keeper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = k.Renew(context.Background(), k.Session())
	}()
	<-started
	var once sync.Once
	finish = func() { once.Do(func() { close(gate) }); <-done }
	t.Cleanup(finish)
	return a, k, finish
}

// The window asks for the session when an event's clip opens: it must not
// wait until a renewal elsewhere is over.
func TestAccount_SessionNeverWaits(t *testing.T) {
	_, k, _ := renewingAccount(t, newMem())
	got := make(chan *tapo.Session, 1)
	go func() { got <- k.Session() }()
	select {
	case s := <-got:
		if s.Token != "tok1" {
			t.Fatalf("token %q", s.Token)
		}
	case <-time.After(time.Second):
		t.Fatal("Session waits for the renewal: the window freezes")
	}
}

// Signing out while the session is being renewed: the renewed one must not
// go back to the keychain.
func TestAccount_SignOutDuringRenewal(t *testing.T) {
	kr := newMem()
	a, _, finish := renewingAccount(t, kr)
	if err := a.SignOut(); err != nil {
		t.Fatal(err)
	}
	finish()
	if s, pw, err := store.NewWith(kr).LoadSession(); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("after signing out the keychain holds session %+v, password %v (%v)", s, pw != "", err)
	}
}
