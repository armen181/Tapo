package tapo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// IoT services (the Tapo app's "things" platform): camera commands go here,
// not through the old cloud passthrough, which answers "device offline"
// for these cameras. These requests carry the token as "ut|<token>" in
// Authorization and are not signed.

// ServiceURLs maps service ids (e.g. "nbu.iot-app-server.app-v2",
// "tapocare.app.cloud") to their hosts for this account.
func (c *Client) ServiceURLs(ctx context.Context, s *Session, ids ...string) (map[string]string, error) {
	raw, err := c.post(ctx, "getAppServiceUrl", s.AppServerURLV2+"/api/v2/common/getAppServiceUrl",
		map[string]any{"serviceIds": ids}, s, nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		ServiceUrls map[string]string `json:"serviceUrls"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("tapo: getAppServiceUrl: %w", err)
	}
	return r.ServiceUrls, nil
}

// Thing is a device as the IoT platform lists it.
type Thing struct {
	ID     string `json:"thingName"` // the device id
	Model  string `json:"model"`
	URL    string `json:"appServerUrlV2"` // where its commands go
	URL1   string `json:"appServerUrl"`   // older field, used when URL is empty
	Status int    `json:"status"`         // 1 online
}

// Things lists the account's cameras on the IoT platform at iotURL.
func (c *Client) Things(ctx context.Context, s *Session, iotURL string) ([]Thing, error) {
	var all []Thing
	for page := 0; page < 50; page++ {
		q := url.Values{"page": {strconv.Itoa(page)}, "pageSize": {"100"}, "deviceTypes": {"SMART.IPCAMERA"}}
		var r struct {
			Data  []Thing `json:"data"`
			Total int     `json:"total"`
		}
		if err := c.iot(ctx, s, "things", http.MethodGet, iotURL+"/v2/things?"+q.Encode(), nil, nil, &r); err != nil {
			return nil, err
		}
		all = append(all, r.Data...)
		if len(r.Data) < 100 || len(all) >= r.Total {
			break
		}
	}
	return all, nil
}

// CameraRequest is one camera method inside a multipleRequest.
type CameraRequest struct {
	Method string `json:"method"`
	Params any    `json:"params"`
}

// CameraResponse is a method's answer; ErrorCode 0 means it worked.
type CameraResponse struct {
	Method    string          `json:"method"`
	ErrorCode int             `json:"error_code"`
	Result    json.RawMessage `json:"result"`
}

// CameraCall sends reqs to the camera deviceID through its thing URL.
func (c *Client) CameraCall(ctx context.Context, s *Session, thingURL, deviceID string, reqs ...CameraRequest) ([]CameraResponse, error) {
	body := map[string]any{"serviceId": "passthrough", "inputParams": map[string]any{"requestData": map[string]any{
		"method": "multipleRequest", "params": map[string]any{"requests": reqs}}}}
	var r struct {
		OutputParams json.RawMessage `json:"outputParams"`
	}
	where := "camera " + firstMethod(reqs)
	if err := c.iot(ctx, s, where, http.MethodPost, thingURL+"/v1/things/"+url.PathEscape(deviceID)+"/services-sync", body, nil, &r); err != nil {
		return nil, err
	}
	type multi struct {
		ErrorCode int `json:"error_code"`
		Result    struct {
			Responses []CameraResponse `json:"responses"`
		} `json:"result"`
	}
	var out struct {
		ResponseData *multi `json:"responseData"`
		multi
	}
	if err := json.Unmarshal(r.OutputParams, &out); err != nil {
		return nil, fmt.Errorf("tapo: %s: %w", where, err)
	}
	m := out.multi
	if out.ResponseData != nil {
		m = *out.ResponseData
	}
	if m.ErrorCode != 0 {
		return nil, &APIError{Where: where, Code: m.ErrorCode}
	}
	return m.Result.Responses, nil
}

func firstMethod(reqs []CameraRequest) string {
	if len(reqs) == 0 {
		return "call"
	}
	return reqs[0].Method
}

// iot sends one IoT-platform request and decodes a 2xx answer into out.
func (c *Client) iot(ctx context.Context, s *Session, where, method, rawURL string, body any, extra map[string]string, out any) error {
	if err := checkServerURL(rawURL); err != nil {
		return fmt.Errorf("tapo: %s: %w", where, err)
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "ut|"+s.Token)
	req.Header.Set("app-cid", "app:"+AppType+":"+s.TerminalUUID)
	req.Header.Set("x-app-name", AppType)
	req.Header.Set("x-app-version", AppVersion)
	req.Header.Set("x-term-id", s.TerminalUUID)
	req.Header.Set("x-ospf", "Android 14")
	req.Header.Set("x-net-type", "wifi")
	req.Header.Set("x-strict", "0")
	req.Header.Set("x-locale", "en_US")
	req.Header.Set("User-Agent", AppType+"/"+AppVersion+"(Linux/;Android 14)")
	req.Header.Set("Content-Type", "application/json;charset=UTF-8")
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return fmt.Errorf("tapo: %s: %w", where, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return fmt.Errorf("tapo: %s: %w", where, err)
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return &APIError{Where: where, Code: iotTokenExpired, Msg: "session expired"}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(raw, &e) == nil && e.Code != 0 {
			return &APIError{Where: where, Code: e.Code, Msg: e.Message}
		}
		return &APIError{Where: where, Code: -resp.StatusCode, Msg: http.StatusText(resp.StatusCode)}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("tapo: %s: non-JSON response (HTTP %d)", where, resp.StatusCode)
	}
	return nil
}

// iotTokenExpired is the IoT platform's "token expired" (NbuCloudException).
const iotTokenExpired = -5001
