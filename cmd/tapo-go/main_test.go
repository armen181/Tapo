package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
)

type memKeyring struct {
	mu      sync.Mutex
	m       map[string]string
	failSet bool
	failGet bool
}

func (k *memKeyring) Get(s, u string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.failGet {
		return "", errors.New("org.freedesktop.secrets was not provided by any .service files")
	}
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

// fakeCloud answers the three cloud calls the CLI makes.
func fakeCloud(t *testing.T) *httptest.Server {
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
				map[string]any{"deviceId": "D1", "deviceType": "SMART.IPCAMERA", "deviceModel": "C200", "alias": "Front Door", "status": 1},
				map[string]any{"deviceId": "D2", "deviceType": "HOMEWIFISYSTEM", "deviceModel": "Deco X20", "alias": "Deco"},
			}}}
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// useFakes points newApp at the fake cloud and keyring for this test.
func useFakes(t *testing.T, kr *memKeyring, env map[string]string) {
	srv := fakeCloud(t)
	orig := newApp
	newApp = func(in io.Reader, out, errOut io.Writer) *app {
		a := orig(in, out, errOut)
		a.cloud = &tapo.Client{HTTP: srv.Client(), LoginBase: srv.URL}
		a.store = store.NewWith(kr)
		a.getenv = func(k string) string { return env[k] }
		return a
	}
	t.Cleanup(func() { newApp = orig })
}

func runCLI(stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestRun_Usage(t *testing.T) {
	code, out, _ := runCLI("")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, cmd := range []string{"login", "logout", "list", "play", "serve", "capture"} {
		if !strings.Contains(out, cmd) {
			t.Errorf("usage misses %q", cmd)
		}
	}
	if code, _, errOut := runCLI("", "bogus"); code != 2 || !strings.Contains(errOut, "bogus") {
		t.Fatalf("unknown command: exit %d stderr %q", code, errOut)
	}
}

func TestRun_LoginListLogout(t *testing.T) {
	kr := &memKeyring{m: map[string]string{}}
	useFakes(t, kr, nil)

	code, out, errOut := runCLI("pw\n", "login", "-email", "me@x")
	if code != 0 || !strings.Contains(out, "Signed in as me@x (1 cameras)") {
		t.Fatalf("login: exit %d out %q err %q", code, out, errOut)
	}
	code, out, _ = runCLI("", "list")
	if code != 0 || !strings.Contains(out, "Front Door") || !strings.Contains(out, "front-door") || strings.Contains(out, "Deco") {
		t.Fatalf("list: exit %d out %q", code, out)
	}
	if strings.Contains(out, "STATUS") {
		t.Fatalf("list shows the meaningless STATUS column: %q", out)
	}
	if _, out, _ = runCLI("", "list", "-all"); !strings.Contains(out, "Deco") {
		t.Fatalf("list -all: %q", out)
	}
	if code, out, _ = runCLI("", "logout"); code != 0 || !strings.Contains(out, "Signed out") {
		t.Fatalf("logout: exit %d out %q", code, out)
	}
	if code, _, errOut = runCLI("", "list"); code != 1 || !strings.Contains(errOut, "tapo-go login") {
		t.Fatalf("list after logout: exit %d err %q", code, errOut)
	}
}

func TestRun_LoginPromptsForEmail(t *testing.T) {
	useFakes(t, &memKeyring{m: map[string]string{}}, nil)
	code, out, errOut := runCLI("me@x\npw\n", "login")
	if code != 0 || !strings.Contains(out, "Email: ") || !strings.Contains(out, "Signed in as me@x") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestRun_LoginEnvCredentials(t *testing.T) {
	useFakes(t, &memKeyring{m: map[string]string{}}, map[string]string{"TAPO_USER": "me@x", "TAPO_PASS": "pw"})
	code, out, errOut := runCLI("", "login")
	if code != 0 || strings.Contains(out, "Email:") || !strings.Contains(out, "Signed in as me@x") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestRun_LoginWrongPassword(t *testing.T) {
	useFakes(t, &memKeyring{m: map[string]string{}}, nil)
	code, _, errOut := runCLI("bad\n", "login", "-email", "me@x")
	if code != 1 || !strings.Contains(errOut, "wrong password") {
		t.Fatalf("exit %d err %q", code, errOut)
	}
}

func TestRun_LoginKeychainFailure(t *testing.T) {
	useFakes(t, &memKeyring{m: map[string]string{}, failSet: true}, nil)
	code, out, errOut := runCLI("pw\n", "login", "-email", "me@x")
	if code != 0 || !strings.Contains(out, "Signed in as me@x") || !strings.Contains(errOut, "warning: could not save") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestRun_NoKeychainSignsInForRun(t *testing.T) {
	useFakes(t, &memKeyring{m: map[string]string{}, failGet: true, failSet: true},
		map[string]string{"TAPO_USER": "me@x", "TAPO_PASS": "pw"})
	code, out, errOut := runCLI("", "list")
	if code != 0 || !strings.Contains(out, "Front Door") || !strings.Contains(errOut, "for this run only") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

func TestRun_NoKeychainPrompts(t *testing.T) {
	useFakes(t, &memKeyring{m: map[string]string{}, failGet: true, failSet: true}, nil)
	code, out, errOut := runCLI("me@x\npw\n", "list")
	if code != 0 || !strings.Contains(out, "Email: ") || !strings.Contains(out, "Front Door") {
		t.Fatalf("exit %d out %q err %q", code, out, errOut)
	}
}

type orderListener struct {
	net.Listener
	log *[]string
}

func (l orderListener) Close() error { *l.log = append(*l.log, "listener"); return l.Listener.Close() }

func TestStopServing_ClosesListenerFirst(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	srv := &http.Server{}
	stopServing(orderListener{ln, &log}, func() { log = append(log, "streams") }, srv)
	if len(log) < 2 || log[0] != "listener" || log[1] != "streams" {
		t.Fatalf("order %v: new connections must stop before the streams close", log)
	}
}

func TestDisplayBases(t *testing.T) {
	addrs := func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("127.0.0.1"), Mask: net.CIDRMask(8, 32)},
			&net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("fe80::1"), Mask: net.CIDRMask(64, 128)},
		}, nil
	}
	got := displayBases(&net.TCPAddr{IP: net.IPv4zero, Port: 8080}, addrs)
	if len(got) != 2 || got[0] != "http://127.0.0.1:8080" || got[1] != "http://192.168.1.20:8080" {
		t.Fatalf("bases %v, want this machine's addresses instead of 0.0.0.0", got)
	}
	if got := displayBases(&net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 9}, addrs); len(got) != 1 || got[0] != "http://127.0.0.1:9" {
		t.Fatalf("specific address: %v", got)
	}
}

func TestPrimaryBase(t *testing.T) {
	bases := []string{"http://127.0.0.1:8080", "http://192.168.1.20:8080", "http://172.17.0.1:8080"}
	if got := primaryBase(bases); got != "http://192.168.1.20:8080" {
		t.Fatalf("camera URLs use %s, want the first network address (docker/VPN come later)", got)
	}
	if got := primaryBase(bases[:1]); got != "http://127.0.0.1:8080" {
		t.Fatalf("loopback only: %s", got)
	}
}

func TestVersionCommand(t *testing.T) {
	old := buildVersion
	t.Cleanup(func() { buildVersion = old })
	buildVersion = "v0.1.0"
	code, out, _ := runCLI("", "version")
	if code != 0 || strings.TrimSpace(out) != "tapo-go v0.1.0" {
		t.Fatalf("version: exit %d, %q", code, out)
	}
	buildVersion = ""
	if _, out, _ := runCLI("", "version"); !strings.Contains(out, "development build") {
		t.Fatalf("unstamped version: %q", out)
	}
	if _, out, _ := runCLI(""); !strings.Contains(out, "version") {
		t.Fatal("usage doesn't list the version command")
	}
}
