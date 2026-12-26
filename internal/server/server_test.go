package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/hub"
	mt "github.com/armen181/Tapo/internal/media/mediatest"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

var (
	frontDoor = tapo.Device{DeviceID: "D1", DeviceType: "SMART.IPCAMERA", Model: "C200", Alias: "Front Door", Status: 1}
	deco      = tapo.Device{DeviceID: "D2", DeviceType: "HOMEWIFISYSTEM", Model: "Deco X20", Alias: "Deco"}
)

type fakeUp struct {
	done chan struct{}
	once sync.Once
}

func (u *fakeUp) Done() <-chan struct{} { return u.done }
func (u *fakeUp) Err() error            { return errors.New("closed") }
func (u *fakeUp) Close() error          { u.once.Do(func() { close(u.done) }); return nil }

// mode: "ts" / "h264" push a keyframe chunk every 10 ms; "silent" pushes
// nothing; "fail" makes negotiation fail.
type source struct {
	mode string
	m    *hub.Manager
}

func tsChunk() []byte {
	return bytes.Join([][]byte{
		mt.PAT(0x1000), mt.PMT(0x1000, mt.Stream{Type: 0x1B, PID: 0x100}),
		mt.Packet(0x100, true, mt.H264Keyframe()),
	}, nil)
}

func newSource(mode string) *source {
	s := &source{mode: mode}
	s.m = hub.NewManager(func(tapo.Device) *hub.Hub {
		return hub.New(hub.Config{
			Name: "test",
			Negotiate: func(context.Context) (*relay.StreamInfo, error) {
				if mode == "fail" {
					return nil, errors.New("camera offline")
				}
				return &relay.StreamInfo{Host: "relay.example"}, nil
			},
			Dial: func(_ context.Context, _ *relay.StreamInfo, onVideo func([]byte, bool)) (hub.Upstream, error) {
				up := &fakeUp{done: make(chan struct{})}
				if mode == "ts" || mode == "h264" {
					go func() {
						t := time.NewTicker(10 * time.Millisecond)
						defer t.Stop()
						for {
							select {
							case <-up.done:
								return
							case <-t.C:
								if mode == "ts" {
									onVideo(tsChunk(), true)
								} else {
									onVideo(mt.H264Keyframe(), false)
								}
							}
						}
					}()
				}
				return up, nil
			},
			Grace:       50 * time.Millisecond,
			Backoff:     []time.Duration{time.Millisecond},
			MaxFailures: 1,
		})
	})
	return s
}

func (s *source) Devices() []tapo.Device        { return []tapo.Device{frontDoor, deco} }
func (s *source) Hub(d tapo.Device) *hub.Hub    { return s.m.Hub(d) }
func (s *source) hubFor(d tapo.Device) *hub.Hub { return s.m.Hub(d) }

func start(t *testing.T, src *source, opt Options) *httptest.Server {
	srv := httptest.NewServer(New(src, opt))
	t.Cleanup(func() { srv.Close(); src.m.Close() })
	return srv
}

func get(t *testing.T, url string, hdr map[string]string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func TestServer_ListCameras(t *testing.T) {
	srv := start(t, newSource("ts"), Options{})
	resp := get(t, srv.URL+"/api/cameras", nil)
	defer resp.Body.Close()
	var cams []map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&cams); err != nil {
		t.Fatal(err)
	}
	if len(cams) != 1 || cams[0]["slug"] != "front-door" || cams[0]["stream"] != "/cam/front-door.ts" ||
		cams[0]["id"] != "D1" || cams[0]["name"] != "Front Door" || cams[0]["model"] != "C200" {
		t.Fatalf("cameras = %+v", cams)
	}
	if _, ok := cams[0]["status"]; ok {
		t.Fatalf("cameras list the meaningless status field: %+v", cams[0])
	}
}

func TestServer_StreamTS(t *testing.T) {
	src := newSource("ts")
	srv := start(t, src, Options{})
	resp := get(t, srv.URL+"/cam/front-door.ts", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "video/mp2t" {
		t.Fatalf("status %d type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	first := make([]byte, 188)
	if _, err := io.ReadFull(resp.Body, first); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, mt.PAT(0x1000)) {
		t.Fatalf("stream does not start with the PAT: % x", first[:8])
	}
	resp.Body.Close()
	h := src.hubFor(frontDoor)
	deadline := time.Now().Add(2 * time.Second)
	for h.Running() {
		if time.Now().After(deadline) {
			t.Fatal("hub still running after the client left")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestServer_StreamRaw(t *testing.T) {
	srv := start(t, newSource("h264"), Options{})
	resp := get(t, srv.URL+"/cam/front-door.h264", nil)
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "video/h264" {
		t.Fatalf("status %d type %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
}

func TestServer_UnknownCamera(t *testing.T) {
	srv := start(t, newSource("ts"), Options{})
	resp := get(t, srv.URL+"/cam/nope", nil)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 404 || !strings.Contains(string(body), "Front Door") {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestServer_GiveUp502(t *testing.T) {
	srv := start(t, newSource("fail"), Options{})
	resp := get(t, srv.URL+"/cam/front-door.ts", nil)
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 502 || !strings.Contains(string(body), "gave up") {
		t.Fatalf("status %d body %q", resp.StatusCode, body)
	}
}

func TestServer_FirstDataTimeout(t *testing.T) {
	srv := start(t, newSource("silent"), Options{FirstDataTimeout: 100 * time.Millisecond})
	resp := get(t, srv.URL+"/cam/front-door.ts", nil)
	defer resp.Body.Close()
	if resp.StatusCode != 504 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestServer_AccessKey(t *testing.T) {
	srv := start(t, newSource("ts"), Options{AccessKey: "k"})
	for _, c := range []struct {
		path string
		hdr  map[string]string
		want int
	}{
		{"/api/cameras", nil, 401},
		{"/api/cameras?key=x", nil, 401},
		{"/api/cameras?key=k", nil, 200},
		{"/api/cameras", map[string]string{"X-Access-Key": "k"}, 200},
	} {
		resp := get(t, srv.URL+c.path, c.hdr)
		resp.Body.Close()
		if resp.StatusCode != c.want {
			t.Errorf("%s %v → %d, want %d", c.path, c.hdr, resp.StatusCode, c.want)
		}
	}
}

func TestServer_RejectsForeignHost(t *testing.T) {
	srv := start(t, newSource("ts"), Options{})
	for host, want := range map[string]int{
		"evil.example:8080": 403, // DNS rebinding: a website pointing its name at 127.0.0.1
		"evil.example":      403,
		"localhost:8080":    200,
		"127.0.0.1:9":       200,
		"[::1]:8080":        200,
	} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/cameras", nil)
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("Host %q → %d, want %d", host, resp.StatusCode, want)
		}
	}
}

func TestServer_AccessKeyAllowsAnyHost(t *testing.T) {
	srv := start(t, newSource("ts"), Options{AccessKey: "k"})
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/cameras?key=k", nil)
	req.Host = "nas.lan:8080" // LAN access by name is the point of the key
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
}

func TestServer_HeadDoesNotStream(t *testing.T) {
	src := newSource("ts")
	srv := start(t, src, Options{})
	resp, err := http.Head(srv.URL + "/cam/front-door.ts")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "video/mp2t" {
		t.Fatalf("HEAD: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if src.hubFor(frontDoor).Running() {
		t.Fatal("HEAD started a relay session")
	}
	if resp, _ := http.Head(srv.URL + "/cam/nope.ts"); resp == nil || resp.StatusCode != http.StatusNotFound {
		t.Fatalf("HEAD of an unknown camera: %v", resp)
	}
}
