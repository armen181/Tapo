package tapo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func bytesReader(b []byte) *bytes.Reader { return bytes.NewReader(b) }

func testSession(appServer string) *Session {
	return &Session{Username: "me@x", Token: "tok", AppServerURLV2: appServer, TerminalUUID: "T-1"}
}

func TestDevices_QueryAndBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, raw := decodeBody(t, r)
		checkSignature(t, r, raw)
		if r.URL.Path != "/api/v2/common/getDeviceListByPage" {
			t.Errorf("path = %s", r.URL.Path)
		}
		q := r.URL.Query()
		for k, v := range map[string]string{
			"token": "tok", "appName": "TP-Link_Tapo_Android", "appVer": "3.20.512",
			"termID": "T-1", "ospf": "Android", "brand": "TPLINK", "locale": "en_US",
		} {
			if q.Get(k) != v {
				t.Errorf("query %s = %q, want %q", k, q.Get(k), v)
			}
		}
		if r.Header.Get("token") != "" {
			t.Error("token must not be sent as a header")
		}
		if body["index"] != json.Number("0") || body["limit"] != json.Number("100") {
			t.Errorf("body = %v", body)
		}
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"deviceList": []any{
			map[string]any{"deviceId": "D1", "deviceType": "SMART.IPCAMERA", "deviceModel": "C200", "alias": "Front Door", "status": 1},
			map[string]any{"deviceId": "D2", "deviceType": "HOMEWIFISYSTEM", "deviceModel": "Deco X20", "alias": "Deco"},
		}}})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	devs, err := c.Devices(context.Background(), testSession(srv.URL))
	if err != nil {
		t.Fatalf("Devices: %v", err)
	}
	if len(devs) != 2 || !devs[0].IsCamera() || devs[1].IsCamera() {
		t.Fatalf("devices = %+v", devs)
	}
	if devs[0].Model != "C200" || devs[0].Alias != "Front Door" || devs[0].Status != 1 {
		t.Fatalf("device 0 = %+v", devs[0])
	}
}

func TestPassthrough_UsesDeviceHost(t *testing.T) {
	account := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("passthrough must go to the device's appServerUrlV2, got %s", r.URL.Path)
	}))
	defer account.Close()
	device := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, raw := decodeBody(t, r)
		checkSignature(t, r, raw)
		if r.URL.Path != "/api/v2/common/passthrough" {
			t.Errorf("path = %s", r.URL.Path)
		}
		for k, v := range map[string]string{
			"X-Source": "tapo-app", "X-Brand": "TPLINK", "X-Client-Id": "T-1",
			"User-Agent": "p2p-client-native/0.0.1",
		} {
			if r.Header.Get(k) != v {
				t.Errorf("header %s = %q, want %q", k, r.Header.Get(k), v)
			}
		}
		want := map[string]any{
			"requestData": map[string]any{"method": "getLedStatus", "params": map[string]any{}},
			"deviceId":    "D1",
		}
		if !reflect.DeepEqual(body, want) {
			t.Errorf("body = %v", body)
		}
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{
			"response": map[string]any{"error_code": 0, "result": map[string]any{"enabled": "on"}},
		}})
	}))
	defer device.Close()
	c := &Client{HTTP: device.Client(), LoginBase: account.URL}
	d := Device{DeviceID: "D1", DeviceType: "SMART.IPCAMERA", AppServerURLV2: device.URL}
	res, err := c.Passthrough(context.Background(), testSession(account.URL), d, "getLedStatus", nil)
	if err != nil {
		t.Fatalf("Passthrough: %v", err)
	}
	if res["enabled"] != "on" {
		t.Fatalf("result = %v", res)
	}
}

func TestPassthrough_DeviceError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{
			"response": map[string]any{"error_code": -40401, "error_msg": "nope"},
		}})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	_, err := c.Passthrough(context.Background(), testSession(srv.URL), Device{DeviceID: "D1"}, "getLedStatus", nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != -40401 {
		t.Fatalf("err = %v, want APIError -40401", err)
	}
}

func TestPassthrough_Offline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"error_code": -20571, "msg": "Device is offline"})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	_, err := c.Passthrough(context.Background(), testSession(srv.URL), Device{DeviceID: "D1"}, "getLedStatus", nil)
	if !IsOffline(err) {
		t.Fatalf("IsOffline(%v) = false", err)
	}
}

func TestIsCamera(t *testing.T) {
	cases := []struct {
		typ, model string
		want       bool
	}{
		{"SMART.IPCAMERA", "C100", true},
		{"HOMEWIFISYSTEM", "Deco X20", false},
		{"", "C210", true},
		{"", "CX", false},
	}
	for _, c := range cases {
		if got := (Device{DeviceType: c.typ, Model: c.model}).IsCamera(); got != c.want {
			t.Errorf("IsCamera(%q,%q) = %v, want %v", c.typ, c.model, got, c.want)
		}
	}
}

func TestSlug(t *testing.T) {
	cases := []struct {
		d    Device
		want string
	}{
		{Device{Alias: "Front Door"}, "front-door"},
		{Device{Alias: "  Garage #2 "}, "garage-2"},
		{Device{DeviceID: "80ABCDEF"}, "80abcdef"},
		{Device{DeviceName: "Kitchen Cam"}, "kitchen-cam"},
	}
	for _, c := range cases {
		if got := c.d.Slug(); got != c.want {
			t.Errorf("Slug(%+v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestTransportErrorHidesToken(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close() // connection refused
	c := &Client{HTTP: &http.Client{}, LoginBase: url}
	s := testSession(url)
	s.Token = "SECRET-TOKEN-123"
	_, err := c.Devices(context.Background(), s)
	if err == nil {
		t.Fatal("expected a connection error")
	}
	if strings.Contains(err.Error(), "SECRET-TOKEN-123") || strings.Contains(err.Error(), "token=") {
		t.Fatalf("error text leaks the token: %v", err)
	}
}

func TestPassthrough_RejectsNonHTTPSAppServer(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1) }))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	d := Device{DeviceID: "D1", AppServerURLV2: "http://evil.invalid"}
	_, err := c.Passthrough(context.Background(), testSession(srv.URL), d, "getLedStatus", nil)
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("passthrough to an http app server: err %v, want a refusal", err)
	}
}

func TestIsAuthError(t *testing.T) {
	for code, want := range map[int]bool{-20651: true, -20675: true, -20676: true, -20677: true, -23003: true, -5001: true, -20571: false, -40401: false, -1: false} {
		if got := IsAuthError(code); got != want {
			t.Errorf("IsAuthError(%d) = %v, want %v", code, got, want)
		}
	}
}
