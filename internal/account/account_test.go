package account

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"tapo-go/internal/store"
	"tapo-go/internal/tapo"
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
