package tapo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func checkUT(t *testing.T, r *http.Request) {
	t.Helper()
	if got := r.Header.Get("Authorization"); got != "ut|tok" {
		t.Errorf("Authorization %q, want ut|tok", got)
	}
	if r.Header.Get("X-Authorization") != "" || r.Header.Get("Content-MD5") != "" {
		t.Error("IoT requests aren't signed")
	}
	if strings.Contains(r.URL.RawQuery, "tok") {
		t.Error("token in the URL")
	}
	for _, h := range []string{"app-cid", "x-app-name", "x-app-version", "x-term-id", "x-ospf", "x-net-type", "x-locale", "User-Agent"} {
		if r.Header.Get(h) == "" {
			t.Errorf("missing header %s", h)
		}
	}
}

func TestServiceURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, raw := decodeBody(t, r)
		checkSignature(t, r, raw)
		if r.URL.Path != "/api/v2/common/getAppServiceUrl" || r.URL.Query().Get("token") != "tok" {
			t.Errorf("request %s", r.URL.Path)
		}
		if ids, _ := body["serviceIds"].([]any); len(ids) != 1 || ids[0] != "nbu.iot-app-server.app-v2" {
			t.Errorf("serviceIds %v", body["serviceIds"])
		}
		writeJSON(w, map[string]any{"error_code": 0, "result": map[string]any{"serviceUrls": map[string]any{"nbu.iot-app-server.app-v2": "https://iot.example"}}})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	got, err := c.ServiceURLs(context.Background(), testSession(srv.URL), "nbu.iot-app-server.app-v2")
	if err != nil || got["nbu.iot-app-server.app-v2"] != "https://iot.example" {
		t.Fatalf("ServiceURLs = %v, %v", got, err)
	}
}

func TestThings_Pages(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checkUT(t, r)
		if r.Method != http.MethodGet || r.URL.Path != "/v2/things" || r.URL.Query().Get("deviceTypes") != "SMART.IPCAMERA" {
			t.Errorf("request %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		page := r.URL.Query().Get("page")
		var data []any
		if page == "0" {
			for i := 0; i < 100; i++ {
				data = append(data, map[string]any{"thingName": "D" + itoa(i), "model": "C100", "appServerUrlV2": "https://thing.example", "status": 1})
			}
		} else {
			data = []any{map[string]any{"thingName": "LAST", "model": "C216", "appServerUrlV2": "https://thing2.example", "status": 0}}
		}
		writeJSON(w, map[string]any{"data": data, "page": page, "pageSize": 100, "total": 101})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	things, err := c.Things(context.Background(), testSession(srv.URL), srv.URL)
	if err != nil || len(things) != 101 {
		t.Fatalf("Things = %d, %v", len(things), err)
	}
	if last := things[100]; last.ID != "LAST" || last.Model != "C216" || last.URL != "https://thing2.example" || last.Status != 0 {
		t.Fatalf("last thing %+v", last)
	}
}

func TestCameraCall(t *testing.T) {
	for _, wrapped := range []bool{true, false} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			checkUT(t, r)
			if r.URL.Path != "/v1/things/D1/services-sync" {
				t.Errorf("path %s", r.URL.Path)
			}
			raw, _ := io.ReadAll(r.Body)
			var body struct {
				ServiceID   string `json:"serviceId"`
				InputParams struct {
					RequestData struct {
						Method string `json:"method"`
						Params struct {
							Requests []struct {
								Method string         `json:"method"`
								Params map[string]any `json:"params"`
							} `json:"requests"`
						} `json:"params"`
					} `json:"requestData"`
				} `json:"inputParams"`
			}
			_ = json.Unmarshal(raw, &body)
			rd := body.InputParams.RequestData
			if body.ServiceID != "passthrough" || rd.Method != "multipleRequest" || len(rd.Params.Requests) != 2 || rd.Params.Requests[0].Method != "getLedStatus" {
				t.Errorf("body %s", raw)
			}
			result := map[string]any{"responses": []any{
				map[string]any{"method": "getLedStatus", "error_code": 0, "result": map[string]any{"led": map[string]any{"config": map[string]any{"enabled": "on"}}}},
				map[string]any{"method": "getPresetConfig", "error_code": -40210, "result": map[string]any{}},
			}}
			out := map[string]any{"error_code": 0, "result": result}
			if wrapped {
				writeJSON(w, map[string]any{"outputParams": map[string]any{"responseData": out}})
			} else {
				writeJSON(w, map[string]any{"outputParams": out})
			}
		}))
		c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
		res, err := c.CameraCall(context.Background(), testSession(srv.URL), srv.URL, "D1",
			CameraRequest{Method: "getLedStatus", Params: map[string]any{"led": map[string]any{"name": []string{"config"}}}},
			CameraRequest{Method: "getPresetConfig", Params: map[string]any{"preset": map[string]any{"name": []string{"preset"}}}})
		srv.Close()
		if err != nil || len(res) != 2 || res[0].ErrorCode != 0 || !strings.Contains(string(res[0].Result), `"enabled":"on"`) || res[1].ErrorCode != -40210 {
			t.Fatalf("wrapped=%v: %+v, %v", wrapped, res, err)
		}
	}
}

func TestCameraCall_Errors(t *testing.T) {
	status := http.StatusUnauthorized
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		writeJSON(w, map[string]any{"code": -1, "message": "boom"})
	}))
	defer srv.Close()
	c := &Client{HTTP: srv.Client(), LoginBase: srv.URL}
	_, err := c.CameraCall(context.Background(), testSession(srv.URL), srv.URL, "D1", CameraRequest{Method: "getLedStatus"})
	var apiErr *APIError
	if !errorsAs(err, &apiErr) || apiErr.Code != -5001 || !IsAuthError(apiErr.Code) {
		t.Fatalf("401: %v, want an auth APIError", err)
	}
	status = http.StatusInternalServerError
	_, err = c.CameraCall(context.Background(), testSession(srv.URL), srv.URL, "D1", CameraRequest{Method: "getLedStatus"})
	if !errorsAs(err, &apiErr) || apiErr.Code != -1 || IsAuthError(apiErr.Code) {
		t.Fatalf("500: %v, want APIError -1", err)
	}
	if _, err := c.CameraCall(context.Background(), testSession(srv.URL), "http://evil.invalid", "D1", CameraRequest{Method: "getLedStatus"}); err == nil {
		t.Fatal("an http thing URL was used")
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func errorsAs(err error, target any) bool { return errors.As(err, target) }
