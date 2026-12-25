package tapo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
)

// decodeBody reads a JSON request body into a map (numbers as json.Number).
func decodeBody(t *testing.T, r *http.Request) (map[string]any, []byte) {
	t.Helper()
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	m := map[string]any{}
	d := json.NewDecoder(bytesReader(raw))
	d.UseNumber()
	if err := d.Decode(&m); err != nil {
		t.Fatalf("decode body %q: %v", raw, err)
	}
	return m, raw
}

var nonceRe = regexp.MustCompile(`Nonce=([^,]+),`)

// checkSignature recomputes the signature for the request and compares.
func checkSignature(t *testing.T, r *http.Request, raw []byte) {
	t.Helper()
	auth := r.Header.Get("X-Authorization")
	m := nonceRe.FindStringSubmatch(auth)
	if m == nil {
		t.Fatalf("no nonce in X-Authorization %q", auth)
	}
	want := SignHeaders(r.URL.Path, raw, m[1])
	if auth != want["X-Authorization"] {
		t.Fatalf("bad signature:\n got %q\nwant %q", auth, want["X-Authorization"])
	}
	if r.Header.Get("Content-MD5") != want["Content-MD5"] {
		t.Fatalf("bad Content-MD5 %q", r.Header.Get("Content-MD5"))
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func TestLogin_Flow(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, raw := decodeBody(t, r)
		checkSignature(t, r, raw)
		switch r.URL.Path {
		case "/api/v2/account/getAccountStatusAndUrl":
			if body["appType"] != "TP-Link_Tapo_Android" || body["cloudUserName"] != "me@x" {
				t.Errorf("status body = %v", body)
			}
			writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"accountApiUrl": srv.URL}})
		case "/api/v2/account/login":
			if body["cloudPassword"] != "pw" || body["terminalUUID"] != "T-1" ||
				body["platform"] != "Android" || body["appVersion"] != "3.20.512" ||
				body["refreshTokenNeeded"] != true {
				t.Errorf("login body = %v", body)
			}
			writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{
				"token": "tok", "refreshToken": "rt",
				"appServerUrlV2": "https://n-aps1-wap.i.tplinkcloud.com",
				"accountId":      "a1", "regionCode": "ap",
			}})
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	s, err := c.Login(context.Background(), "me@x", "pw", "T-1")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	want := Session{
		Username: "me@x", Token: "tok", RefreshToken: "rt", AccountID: "a1", Region: "ap",
		AppServerURLV2: "https://n-aps1-wap.i.tplinkcloud.com", AccountAPIURL: srv.URL, TerminalUUID: "T-1",
	}
	if *s != want {
		t.Fatalf("session =\n %+v\nwant\n %+v", *s, want)
	}
}

func TestLogin_CloudError(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/account/getAccountStatusAndUrl" {
			writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"accountApiUrl": srv.URL}})
			return
		}
		writeJSON(w, map[string]any{"error_code": -20601, "msg": "wrong pw"})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	_, err := c.Login(context.Background(), "me@x", "bad", "T-1")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != -20601 {
		t.Fatalf("err = %v, want APIError -20601", err)
	}
}

func TestLogin_NoToken(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v2/account/getAccountStatusAndUrl" {
			writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"accountApiUrl": srv.URL}})
			return
		}
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"appServerUrlV2": "https://x"}})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	if _, err := c.Login(context.Background(), "me@x", "pw", "T-1"); err == nil {
		t.Fatal("expected an error for a login result without token")
	}
}

func TestCheckServerURL(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://n-aps1-wap.i.tplinkcloud.com": true,
		"http://127.0.0.1:4321":                true, // tests
		"http://localhost:80":                  true,
		"http://evil.example.com":              false,
		"ftp://n-wap.i.tplinkcloud.com":        false,
		"":                                     false,
	} {
		if err := checkServerURL(u); (err == nil) != ok {
			t.Errorf("checkServerURL(%q) = %v, want ok=%v", u, err, ok)
		}
	}
}

func TestLogin_RejectsNonHTTPSURL(t *testing.T) {
	for _, field := range []string{"accountApiUrl", "appServerUrlV2"} {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			account, app := srv.URL, "https://n-aps1-wap.i.tplinkcloud.com"
			if field == "accountApiUrl" {
				account = "http://evil.example.com"
			} else {
				app = "http://evil.example.com"
			}
			switch r.URL.Path {
			case "/api/v2/account/getAccountStatusAndUrl":
				writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"accountApiUrl": account}})
			case "/api/v2/account/login":
				writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"token": "tok", "appServerUrlV2": app}})
			}
		}))
		c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
		_, err := c.Login(context.Background(), "me@x", "pw", "T-1")
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), "https") {
			t.Errorf("%s over http: err %v, want a refusal", field, err)
		}
	}
}
