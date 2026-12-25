package tapo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
)

// Devices lists every device on the account (cameras and others).
func (c *Client) Devices(ctx context.Context, s *Session) ([]Device, error) {
	raw, err := c.post(ctx, "getDeviceListByPage", s.AppServerURLV2+"/api/v2/common/getDeviceListByPage",
		map[string]any{"index": 0, "limit": 100}, s, nil)
	if err != nil {
		return nil, err
	}
	var r struct {
		DeviceList []Device `json:"deviceList"`
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &r); err != nil {
			return nil, fmt.Errorf("tapo: getDeviceListByPage: bad result: %w", err)
		}
	}
	return r.DeviceList, nil
}

// Passthrough sends a device API call (e.g. "getLedStatus") through the
// cloud and returns the device's result object.
func (c *Client) Passthrough(ctx context.Context, s *Session, d Device, method string, params map[string]any) (map[string]any, error) {
	if params == nil {
		params = map[string]any{}
	}
	host := d.AppServerURLV2
	if host == "" {
		host = s.AppServerURLV2
	}
	if err := checkServerURL(host); err != nil {
		return nil, fmt.Errorf("tapo: passthrough %s: %w", method, err)
	}
	where := "passthrough " + method
	raw, err := c.post(ctx, where, host+"/api/v2/common/passthrough", map[string]any{
		"requestData": map[string]any{"method": method, "params": params},
		"deviceId":    d.DeviceID,
	}, s, map[string]string{
		"X-Source":    "tapo-app",
		"X-Brand":     "TPLINK",
		"X-Client-Id": s.TerminalUUID,
		"User-Agent":  "p2p-client-native/0.0.1",
	})
	if err != nil {
		return nil, err
	}
	// The device answer is at result.response; fall back to result itself.
	var outer map[string]json.RawMessage
	if len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		if err := json.Unmarshal(raw, &outer); err != nil {
			return nil, fmt.Errorf("tapo: %s: bad result: %w", where, err)
		}
	}
	respRaw, ok := outer["response"]
	if !ok {
		respRaw = raw
	}
	var resp struct {
		ErrorCode int            `json:"error_code"`
		ErrorMsg  string         `json:"error_msg"`
		Result    map[string]any `json:"result"`
	}
	if len(respRaw) > 0 && !bytes.Equal(respRaw, []byte("null")) {
		if err := json.Unmarshal(respRaw, &resp); err != nil {
			return nil, fmt.Errorf("tapo: %s: bad response: %w", where, err)
		}
	}
	if resp.ErrorCode != 0 {
		return nil, &APIError{Where: where, Code: resp.ErrorCode, Msg: resp.ErrorMsg}
	}
	if resp.Result == nil {
		resp.Result = map[string]any{}
	}
	return resp.Result, nil
}
