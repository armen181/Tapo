package camctl

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/armen181/Tapo/internal/tapo"
)

type fakeKeeper struct {
	mu      sync.Mutex
	s       *tapo.Session
	renewed int
}

func (k *fakeKeeper) Session() *tapo.Session { k.mu.Lock(); defer k.mu.Unlock(); return k.s }
func (k *fakeKeeper) Renew(_ context.Context, used *tapo.Session) (*tapo.Session, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.renewed++
	if k.s == used {
		k.s = &tapo.Session{Token: used.Token + "+"}
	}
	return k.s, nil
}

type fakeCloud struct {
	mu        sync.Mutex
	services  int
	things    int
	thingList []tapo.Thing
	calls     [][]tapo.CameraRequest
	tokens    []string
	answer    func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error)
}

func (c *fakeCloud) ServiceURLs(_ context.Context, _ *tapo.Session, ids ...string) (map[string]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.services++
	return map[string]string{"nbu.iot-app-server.app-v2": "https://iot.example"}, nil
}

func (c *fakeCloud) Things(_ context.Context, _ *tapo.Session, iot string) ([]tapo.Thing, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.things++
	return c.thingList, nil
}

func (c *fakeCloud) CameraCall(_ context.Context, s *tapo.Session, thingURL, id string, reqs ...tapo.CameraRequest) ([]tapo.CameraResponse, error) {
	c.mu.Lock()
	c.calls = append(c.calls, reqs)
	c.tokens = append(c.tokens, s.Token)
	answer := c.answer
	c.mu.Unlock()
	if thingURL != "https://thing.example" || id != "D1" {
		return nil, &tapo.APIError{Code: -404}
	}
	if answer == nil {
		out := make([]tapo.CameraResponse, len(reqs))
		for i, r := range reqs {
			out[i] = tapo.CameraResponse{Method: r.Method, Result: json.RawMessage(`{}`)}
		}
		return out, nil
	}
	return answer(reqs)
}

func setup() (*Controls, *fakeCloud, *fakeKeeper) {
	c := &fakeCloud{thingList: []tapo.Thing{{ID: "D1", URL: "https://thing.example", Model: "C216", Status: 1}}}
	k := &fakeKeeper{s: &tapo.Session{Token: "tok"}}
	return New(c, k), c, k
}

var cam = tapo.Device{DeviceID: "D1", Alias: "Padest"}

func resp(method, result string) tapo.CameraResponse {
	return tapo.CameraResponse{Method: method, Result: json.RawMessage(result)}
}

func TestCamctl_Status(t *testing.T) {
	ctl, c, _ := setup()
	c.answer = func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error) {
		return []tapo.CameraResponse{
			resp("getLedStatus", `{"led":{"config":{"enabled":"on"}}}`),
			resp("getLensMaskConfig", `{"lens_mask":{"lens_mask_info":{"enabled":"off"}}}`),
			resp("getDetectionConfig", `{"motion_detection":{"motion_det":{"enabled":"on","sensitivity":"medium"}}}`),
			{Method: "getDayNightModeConfig", ErrorCode: -40106, Result: json.RawMessage(`{}`)},
			resp("getConnectionType", `{"link_type":"wifi","rssiValue":-71,"ssid":"TEAM-5"}`),
			resp("getSdCardStatus", `{"harddisk_manage":{"hd_info":[{"hd_info_1":{"status":"offline","total_space":"0B","free_space":"0B"}}]}}`),
		}, nil
	}
	st, err := ctl.Status(context.Background(), cam)
	if err != nil {
		t.Fatal(err)
	}
	if !st.LED || st.Privacy || !st.Motion || st.Sensitivity != "medium" || st.WiFiSSID != "TEAM-5" || st.WiFiDBm != -71 || st.SD != "none" {
		t.Fatalf("status %+v", st)
	}
	for _, k := range []string{"led", "privacy", "motion", "wifi", "sd"} {
		if !st.Known[k] {
			t.Errorf("%s not known", k)
		}
	}
	if st.Known["night"] {
		t.Error("night known although the camera refused it")
	}
	if n := len(c.calls); n != 1 || len(c.calls[0]) != 6 {
		t.Fatalf("calls %v: want one batch of 6", c.calls)
	}
}

func params(t *testing.T, r tapo.CameraRequest) string {
	t.Helper()
	b, _ := json.Marshal(r.Params)
	return r.Method + " " + string(b)
}

func TestCamctl_Setters(t *testing.T) {
	ctl, c, _ := setup()
	ctx := context.Background()
	steps := []struct {
		do   func() error
		want string
	}{
		{func() error { return ctl.SetLED(ctx, cam, false) }, `setLedStatus {"led":{"config":{"enabled":"off"}}}`},
		{func() error { return ctl.SetPrivacy(ctx, cam, true) }, `setLensMaskConfig {"lens_mask":{"lens_mask_info":{"enabled":"on"}}}`},
		{func() error { return ctl.SetMotion(ctx, cam, true, "high") }, `setDetectionConfig {"motion_detection":{"motion_det":{"enabled":"on","sensitivity":"high"}}}`},
		{func() error { return ctl.SetNight(ctx, cam, "auto") }, `setDayNightModeConfig {"image":{"common":{"inf_type":"auto"}}}`},
		{func() error { return ctl.Reboot(ctx, cam) }, `rebootDevice {"system":{"reboot":{}}}`},
		{func() error { return ctl.Move(ctx, cam, 10, 0) }, `motorMove {"motor":{"move":{"x_coord":"10","y_coord":"0"}}}`},
		{func() error { return ctl.StopMove(ctx, cam) }, `stopMove {"motor":{"stop":"null"}}`},
		{func() error { return ctl.GotoPreset(ctx, cam, "2") }, `motorMoveToPreset {"preset":{"goto_preset":{"id":"2"}}}`},
		{func() error { return ctl.SavePreset(ctx, cam, "door") }, `addMotorPostion {"preset":{"set_preset":{"name":"door","save_ptz":"1"}}}`},
	}
	for i, s := range steps {
		if err := s.do(); err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if got := params(t, c.calls[len(c.calls)-1][0]); got != s.want {
			t.Errorf("step %d sent %s\nwant %s", i, got, s.want)
		}
	}
}

func TestCamctl_SetterError(t *testing.T) {
	ctl, c, _ := setup()
	c.answer = func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error) {
		return []tapo.CameraResponse{{Method: reqs[0].Method, ErrorCode: -40401}}, nil
	}
	var apiErr *tapo.APIError
	if err := ctl.SetLED(context.Background(), cam, true); !errors.As(err, &apiErr) || apiErr.Code != -40401 {
		t.Fatalf("refused setter: %v", err)
	}
}

func TestCamctl_PTZ(t *testing.T) {
	ctl, c, _ := setup()
	c.answer = func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error) {
		return []tapo.CameraResponse{resp("getPresetConfig", `{"preset":{"preset":{"id":["1","2","3"],"name":["darpas","hayat","ners"]}}}`)}, nil
	}
	presets, ok, err := ctl.PTZ(context.Background(), cam)
	if err != nil || !ok || len(presets) != 3 || presets[1] != (Preset{ID: "2", Name: "hayat"}) {
		t.Fatalf("PTZ = %v %v %v", presets, ok, err)
	}
	c.answer = func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error) {
		return []tapo.CameraResponse{{Method: "getPresetConfig", ErrorCode: -40210}}, nil
	}
	if _, ok, err := ctl.PTZ(context.Background(), cam); ok || err != nil {
		t.Fatalf("no motor: ok %v err %v", ok, err)
	}
}

func TestCamctl_ThingURLCached(t *testing.T) {
	ctl, c, _ := setup()
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		_ = ctl.SetLED(ctx, cam, true)
	}
	if c.services != 1 || c.things != 1 {
		t.Fatalf("service lookups %d, things lists %d: want 1 each", c.services, c.things)
	}
	if err := ctl.SetLED(ctx, tapo.Device{DeviceID: "NEW"}, true); err == nil {
		t.Fatal("unknown camera worked")
	}
	if c.things != 2 {
		t.Fatalf("an unknown camera should reload the things list once (got %d lists)", c.things)
	}
}

func TestCamctl_RenewsOnAuthError(t *testing.T) {
	ctl, c, k := setup()
	first := true
	c.answer = func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error) {
		if first {
			first = false
			return nil, &tapo.APIError{Code: -5001}
		}
		return []tapo.CameraResponse{{Method: reqs[0].Method}}, nil
	}
	if err := ctl.SetLED(context.Background(), cam, true); err != nil {
		t.Fatalf("after renewal: %v", err)
	}
	if k.renewed != 1 || c.tokens[len(c.tokens)-1] != "tok+" {
		t.Fatalf("renewed %d, last token %q", k.renewed, c.tokens[len(c.tokens)-1])
	}
}

func TestCamctl_NoRenewOnOtherError(t *testing.T) {
	ctl, c, k := setup()
	c.answer = func(reqs []tapo.CameraRequest) ([]tapo.CameraResponse, error) {
		return nil, &tapo.APIError{Code: -1}
	}
	if err := ctl.SetLED(context.Background(), cam, true); err == nil || k.renewed != 0 {
		t.Fatalf("err %v renewed %d", err, k.renewed)
	}
}

func TestCamctl_UnknownCameraNotReloadedEveryCall(t *testing.T) {
	ctl, c, _ := setup()
	for i := 0; i < 5; i++ {
		_ = ctl.SetLED(context.Background(), tapo.Device{DeviceID: "GONE"}, true)
	}
	if c.things > 2 {
		t.Fatalf("%d things lists for one unknown camera, want at most 2", c.things)
	}
}

func TestCamctl_FallbackAppServerURL(t *testing.T) {
	ctl, c, _ := setup()
	c.thingList = []tapo.Thing{{ID: "D1", URL1: "https://thing.example"}} // no appServerUrlV2
	if err := ctl.SetLED(context.Background(), cam, true); err != nil {
		t.Fatalf("thing without appServerUrlV2: %v", err)
	}
}
