package relay

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

var (
	testSession = &tapo.Session{Username: "me@x", Token: "tok", AppServerURLV2: "https://n-aps1-wap.i.tplinkcloud.com", TerminalUUID: "T-1"}
	testDevice  = tapo.Device{DeviceID: "D1", DeviceType: "SMART.IPCAMERA", Model: "C200", Alias: "Front Door"}
)

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func testNegotiator(srv *httptest.Server) *Negotiator {
	return &Negotiator{HTTP: srv.Client(), BaseURL: func(string) string { return srv.URL }, Calls: 2, Pause: 0}
}

func TestRegion(t *testing.T) {
	for in, want := range map[string]string{
		"https://n-aps1-wap.i.tplinkcloud.com":  "aps1",
		"https://n-euw1-wap-gw.tplinkcloud.com": "euw1",
		"https://x.example":                     "aps1",
		"::bad":                                 "aps1",
	} {
		if got := Region(in); got != want {
			t.Errorf("Region(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStreamInfo_RequestShape(t *testing.T) {
	sig := regexp.MustCompile(`^[0-9A-Za-z]{10}$`)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/v2/relay/request" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		for k, v := range map[string]string{
			"Authorization": "tok", "User-Agent": "Tapo_APP/3.20.512_Android/Android 15",
			"X-Client-Id": "T-1", "X-Source": "tapo-app", "X-Brand": "TPLINK", "X-Ca-Type": "cloud-self",
		} {
			if got := r.Header.Get(k); got != v {
				t.Errorf("header %s = %q, want %q", k, got, v)
			}
		}
		if s := r.Header.Get("X-Request-Signature"); !sig.MatchString(s) {
			t.Errorf("X-Request-Signature = %q", s)
		}
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.UseNumber()
		_ = d.Decode(&body)
		want := map[string]any{
			"deviceId": "D1", "deviceType": "SMART.IPCAMERA", "playerId": "T-1",
			"cloudType": json.Number("2"), "rootCaVer": "1", "dataTimeoutCount": json.Number("0"),
			"streamType": json.Number("0"), "preConnection": json.Number("0"), "resolution": "VGA",
		}
		if !reflect.DeepEqual(body, want) {
			t.Errorf("body = %v", body)
		}
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{
			"relayUrl": "https://relay.example:443/relayservice?deviceid=D1&type=video",
		}})
	}))
	defer srv.Close()
	info, err := testNegotiator(srv).StreamInfo(context.Background(), testSession, testDevice, QualitySD)
	if err != nil {
		t.Fatalf("StreamInfo: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2", hits.Load())
	}
	want := StreamInfo{
		URL:  "https://relay.example:443/relayservice?deviceid=D1&type=video",
		Host: "relay.example:443", Path: "/relayservice?deviceid=D1&type=video",
		AuthToken: "tok", ClientUUID: "T-1", ClientModel: "C200", Quality: QualitySD,
	}
	if *info != want {
		t.Fatalf("info =\n %+v\nwant\n %+v", *info, want)
	}
}

func TestStreamInfo_UsesLastAnswer(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u := "https://a.example/relayservice?x=1"
		if n.Add(1) == 2 {
			u = "https://b.example/relayservice?x=2"
		}
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"relayUrl": u}})
	}))
	defer srv.Close()
	info, err := testNegotiator(srv).StreamInfo(context.Background(), testSession, testDevice, QualitySD)
	if err != nil || info.Host != "b.example" {
		t.Fatalf("info = %+v %v", info, err)
	}
}

func TestStreamInfo_BussinessURLFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"error_code": 0, "data": map[string]any{"relayBussinessUrl": "https://c.example/r?y=1"}})
	}))
	defer srv.Close()
	info, err := testNegotiator(srv).StreamInfo(context.Background(), testSession, testDevice, QualitySD)
	if err != nil || info.URL != "https://c.example/r?y=1" {
		t.Fatalf("info = %+v %v", info, err)
	}
}

func TestStreamInfo_APIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"error_code": -1100, "msg": "invalid params"})
	}))
	defer srv.Close()
	_, err := testNegotiator(srv).StreamInfo(context.Background(), testSession, testDevice, QualitySD)
	var apiErr *tapo.APIError
	if !errors.As(err, &apiErr) || apiErr.Code != -1100 {
		t.Fatalf("err = %v", err)
	}
}

func TestStreamInfo_NoURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{}})
	}))
	defer srv.Close()
	_, err := testNegotiator(srv).StreamInfo(context.Background(), testSession, testDevice, QualitySD)
	if err == nil || !strings.Contains(err.Error(), "relayUrl") {
		t.Fatalf("err = %v", err)
	}
}

func TestStreamInfo_CancelDuringPause(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"relayUrl": "https://a.example/r?x=1"}})
	}))
	defer srv.Close()
	n := testNegotiator(srv)
	n.Pause = 5 * time.Second
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	start := time.Now()
	_, err := n.StreamInfo(ctx, testSession, testDevice, QualitySD)
	if !errors.Is(err, context.Canceled) || time.Since(start) > time.Second {
		t.Fatalf("err = %v after %v", err, time.Since(start))
	}
}

func TestStreamInfo_Quality(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		got, _ = body["resolution"].(string)
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"relayUrl": "https://r.example/x?y=1"}})
	}))
	defer srv.Close()
	info, err := testNegotiator(srv).StreamInfo(context.Background(), testSession, testDevice, QualityHD)
	if err != nil || got != "HD" || info.Quality != QualityHD {
		t.Fatalf("resolution sent %q, info %+v, err %v", got, info, err)
	}
}
