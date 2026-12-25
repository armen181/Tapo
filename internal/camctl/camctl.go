// Package camctl controls cameras through the Tapo IoT platform: status
// (LED, privacy, motion detection, night vision, Wi-Fi, SD card), the
// switches, restart and pan/tilt with saved positions.
package camctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"tapo-go/internal/tapo"
)

// Keeper hands out the session and renews it (*store.Keeper).
type Keeper interface {
	Session() *tapo.Session
	Renew(ctx context.Context, used *tapo.Session) (*tapo.Session, error)
}

// Cloud is the IoT part of *tapo.Client.
type Cloud interface {
	ServiceURLs(ctx context.Context, s *tapo.Session, ids ...string) (map[string]string, error)
	Things(ctx context.Context, s *tapo.Session, iotURL string) ([]tapo.Thing, error)
	CameraCall(ctx context.Context, s *tapo.Session, thingURL, deviceID string, reqs ...tapo.CameraRequest) ([]tapo.CameraResponse, error)
}

const iotService = "nbu.iot-app-server.app-v2"

// Controls talks to the cameras of one signed-in account.
type Controls struct {
	c Cloud
	k Keeper

	mu   sync.Mutex
	urls map[string]string // device id → thing URL
}

// New returns controls for the account behind k.
func New(c Cloud, k Keeper) *Controls { return &Controls{c: c, k: k} }

// Status is what the camera reports. Known says which parts it answered.
type Status struct {
	LED, Privacy, Motion bool
	Sensitivity          string // low | medium | high
	Night                string // auto | on | off
	WiFiSSID             string
	WiFiDBm              int
	SD                   string // none | ok | full | the camera's own word
	SDTotal, SDFree      string
	Known                map[string]bool
}

type req = tapo.CameraRequest

func m(kv ...any) map[string]any {
	out := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// Status reads everything shown in Info and Controls in one call.
func (c *Controls) Status(ctx context.Context, d tapo.Device) (Status, error) {
	res, err := c.call(ctx, d,
		req{Method: "getLedStatus", Params: m("led", m("name", []string{"config"}))},
		req{Method: "getLensMaskConfig", Params: m("lens_mask", m("name", []string{"lens_mask_info"}))},
		req{Method: "getDetectionConfig", Params: m("motion_detection", m("name", []string{"motion_det"}))},
		req{Method: "getDayNightModeConfig", Params: m("image", m("name", []string{"common"}))},
		req{Method: "getConnectionType", Params: m("network", m("get_connection_type", []string{"null"}))},
		req{Method: "getSdCardStatus", Params: m("harddisk_manage", m("table", []string{"hd_info"}))},
	)
	if err != nil {
		return Status{}, err
	}
	st := Status{Known: map[string]bool{}}
	for _, r := range res {
		if r.ErrorCode != 0 {
			continue
		}
		switch r.Method {
		case "getLedStatus":
			var v struct {
				Led struct{ Config struct{ Enabled string } }
			}
			if json.Unmarshal(r.Result, &v) == nil && v.Led.Config.Enabled != "" {
				st.LED, st.Known["led"] = v.Led.Config.Enabled == "on", true
			}
		case "getLensMaskConfig":
			var v struct {
				LensMask struct {
					Info struct{ Enabled string } `json:"lens_mask_info"`
				} `json:"lens_mask"`
			}
			if json.Unmarshal(r.Result, &v) == nil && v.LensMask.Info.Enabled != "" {
				st.Privacy, st.Known["privacy"] = v.LensMask.Info.Enabled == "on", true
			}
		case "getDetectionConfig":
			var v struct {
				MD struct {
					Det struct{ Enabled, Sensitivity string } `json:"motion_det"`
				} `json:"motion_detection"`
			}
			if json.Unmarshal(r.Result, &v) == nil && v.MD.Det.Enabled != "" {
				st.Motion, st.Sensitivity, st.Known["motion"] = v.MD.Det.Enabled == "on", v.MD.Det.Sensitivity, true
			}
		case "getDayNightModeConfig":
			var v struct {
				Image struct {
					Common struct {
						InfType string `json:"inf_type"`
					} `json:"common"`
				} `json:"image"`
			}
			if json.Unmarshal(r.Result, &v) == nil && v.Image.Common.InfType != "" {
				st.Night, st.Known["night"] = v.Image.Common.InfType, true
			}
		case "getConnectionType":
			var v struct {
				SSID string `json:"ssid"`
				RSSI int    `json:"rssiValue"`
			}
			if json.Unmarshal(r.Result, &v) == nil && v.SSID != "" {
				st.WiFiSSID, st.WiFiDBm, st.Known["wifi"] = v.SSID, v.RSSI, true
			}
		case "getSdCardStatus":
			var v struct {
				HD struct {
					Info []map[string]struct {
						Status string `json:"status"`
						Total  string `json:"total_space"`
						Free   string `json:"free_space"`
					} `json:"hd_info"`
				} `json:"harddisk_manage"`
			}
			if json.Unmarshal(r.Result, &v) == nil && len(v.HD.Info) > 0 {
				for _, info := range v.HD.Info[0] {
					st.SD, st.SDTotal, st.SDFree = sdWord(info.Status), info.Total, info.Free
					st.Known["sd"] = true
				}
			}
		}
	}
	return st, nil
}

// sdWord turns the camera's SD status into none / ok / full (or keeps it).
func sdWord(s string) string {
	switch s {
	case "offline", "":
		return "none"
	case "normal":
		return "ok"
	case "insufficient", "full":
		return "full"
	}
	return s
}

// SetLED switches the status LED.
func (c *Controls) SetLED(ctx context.Context, d tapo.Device, on bool) error {
	return c.do(ctx, d, req{Method: "setLedStatus", Params: m("led", m("config", m("enabled", onOff(on))))})
}

// SetPrivacy covers (on) or uncovers the lens.
func (c *Controls) SetPrivacy(ctx context.Context, d tapo.Device, on bool) error {
	return c.do(ctx, d, req{Method: "setLensMaskConfig", Params: m("lens_mask", m("lens_mask_info", m("enabled", onOff(on))))})
}

// SetMotion switches motion detection and sets its sensitivity.
func (c *Controls) SetMotion(ctx context.Context, d tapo.Device, on bool, sensitivity string) error {
	det := m("enabled", onOff(on))
	if sensitivity != "" {
		det["sensitivity"] = sensitivity
	}
	return c.do(ctx, d, req{Method: "setDetectionConfig", Params: m("motion_detection", m("motion_det", det))})
}

// SetNight sets night vision: auto, on or off.
func (c *Controls) SetNight(ctx context.Context, d tapo.Device, mode string) error {
	return c.do(ctx, d, req{Method: "setDayNightModeConfig", Params: m("image", m("common", m("inf_type", mode)))})
}

// Reboot restarts the camera.
func (c *Controls) Reboot(ctx context.Context, d tapo.Device) error {
	return c.do(ctx, d, req{Method: "rebootDevice", Params: m("system", m("reboot", map[string]any{}))})
}

// Preset is a saved pan/tilt position.
type Preset struct{ ID, Name string }

// PTZ reports whether the camera can pan/tilt, with its saved positions.
func (c *Controls) PTZ(ctx context.Context, d tapo.Device) ([]Preset, bool, error) {
	res, err := c.call(ctx, d, req{Method: "getPresetConfig", Params: m("preset", m("name", []string{"preset"}))})
	if err != nil {
		return nil, false, err
	}
	if len(res) == 0 || res[0].ErrorCode != 0 {
		return nil, false, nil // no motor
	}
	var v struct {
		Preset struct {
			Preset struct {
				ID   []string `json:"id"`
				Name []string `json:"name"`
			} `json:"preset"`
		} `json:"preset"`
	}
	if err := json.Unmarshal(res[0].Result, &v); err != nil {
		return nil, true, fmt.Errorf("camctl: presets: %w", err)
	}
	var out []Preset
	for i, id := range v.Preset.Preset.ID {
		p := Preset{ID: id, Name: id}
		if i < len(v.Preset.Preset.Name) {
			p.Name = v.Preset.Preset.Name[i]
		}
		out = append(out, p)
	}
	return out, true, nil
}

// Move turns the camera by a relative step (dx right, dy up).
func (c *Controls) Move(ctx context.Context, d tapo.Device, dx, dy int) error {
	return c.do(ctx, d, req{Method: "motorMove", Params: m("motor", m("move", m("x_coord", strconv.Itoa(dx), "y_coord", strconv.Itoa(dy))))})
}

// StopMove stops a pan/tilt movement.
func (c *Controls) StopMove(ctx context.Context, d tapo.Device) error {
	return c.do(ctx, d, req{Method: "stopMove", Params: m("motor", m("stop", "null"))})
}

// GotoPreset turns the camera to a saved position.
func (c *Controls) GotoPreset(ctx context.Context, d tapo.Device, id string) error {
	return c.do(ctx, d, req{Method: "motorMoveToPreset", Params: m("preset", m("goto_preset", m("id", id)))})
}

// SavePreset saves the current position under name.
func (c *Controls) SavePreset(ctx context.Context, d tapo.Device, name string) error {
	return c.do(ctx, d, req{Method: "addMotorPostion", Params: m("preset", m("set_preset", m("name", name, "save_ptz", "1")))})
}

// do sends one command and fails if the camera refused it.
func (c *Controls) do(ctx context.Context, d tapo.Device, r req) error {
	res, err := c.call(ctx, d, r)
	if err != nil {
		return err
	}
	for _, x := range res {
		if x.ErrorCode != 0 {
			return &tapo.APIError{Where: x.Method, Code: x.ErrorCode}
		}
	}
	return nil
}

// call sends reqs to the camera, renewing an expired session once.
func (c *Controls) call(ctx context.Context, d tapo.Device, reqs ...req) ([]tapo.CameraResponse, error) {
	u, err := c.thingURL(ctx, d.DeviceID)
	if err != nil {
		return nil, err
	}
	s := c.k.Session()
	res, err := c.c.CameraCall(ctx, s, u, d.DeviceID, reqs...)
	var apiErr *tapo.APIError
	if errors.As(err, &apiErr) && tapo.IsAuthError(apiErr.Code) {
		fresh, rerr := c.k.Renew(ctx, s)
		if rerr != nil {
			return nil, fmt.Errorf("%w; renewing the session failed: %v", err, rerr)
		}
		return c.c.CameraCall(ctx, fresh, u, d.DeviceID, reqs...)
	}
	return res, err
}

// thingURL finds the camera's command URL, loading the things list once
// (and once more for a camera it doesn't know yet).
func (c *Controls) thingURL(ctx context.Context, id string) (string, error) {
	c.mu.Lock()
	u, ok := c.urls[id]
	c.mu.Unlock()
	if ok {
		return u, nil
	}
	if err := c.load(ctx); err != nil { // first use, or a camera added since
		return "", err
	}
	c.mu.Lock()
	u, ok = c.urls[id]
	c.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("camctl: camera %s is not on the IoT platform", id)
	}
	return u, nil
}

func (c *Controls) load(ctx context.Context) error {
	s := c.k.Session()
	svc, err := c.c.ServiceURLs(ctx, s, iotService)
	if err != nil {
		return err
	}
	iot := svc[iotService]
	if iot == "" {
		return errors.New("camctl: no IoT service for this account")
	}
	things, err := c.c.Things(ctx, s, iot)
	if err != nil {
		return err
	}
	urls := map[string]string{}
	for _, t := range things {
		urls[t.ID] = t.URL
	}
	c.mu.Lock()
	c.urls = urls
	c.mu.Unlock()
	return nil
}
