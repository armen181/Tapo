// Package server serves camera streams over local HTTP so any player
// (mpv, VLC) and, later, the browser UI can open them.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/tapo"
)

// Source provides the cameras and their hubs.
type Source interface {
	Devices() []tapo.Device
	Hub(d tapo.Device) *hub.Hub
}

// Options configures the server.
type Options struct {
	// AccessKey, when set, is required on every request as ?key= or the
	// X-Access-Key header (used when listening beyond localhost).
	AccessKey string
	// FirstDataTimeout bounds the wait for a camera's first video (30 s).
	FirstDataTimeout time.Duration
}

const writeTimeout = 30 * time.Second

// New returns the HTTP handler.
func New(src Source, opt Options) http.Handler {
	if opt.FirstDataTimeout <= 0 {
		opt.FirstDataTimeout = 30 * time.Second
	}
	s := &server{src: src, opt: opt}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/cameras", s.cameras)
	mux.HandleFunc("GET /cam/{name}", s.stream)
	if opt.AccessKey == "" {
		return localOnly(mux)
	}
	return s.requireKey(mux)
}

// localOnly rejects requests not addressed to a loopback name. Without it a
// website could point its own hostname at 127.0.0.1 (DNS rebinding) and read
// camera streams from the user's browser as if they were same-origin.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = strings.Trim(r.Host, "[]")
		}
		ip := net.ParseIP(host)
		if !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type server struct {
	src Source
	opt Options
}

func (s *server) requireKey(next http.Handler) http.Handler {
	want := []byte(s.opt.AccessKey)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.URL.Query().Get("key")
		if got == "" {
			got = r.Header.Get("X-Access-Key")
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			http.Error(w, "access key required", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type cameraJSON struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Slug   string `json:"slug"`
	Model  string `json:"model"`
	Stream string `json:"stream"`
}

func (s *server) cameras(w http.ResponseWriter, r *http.Request) {
	out := []cameraJSON{}
	for _, d := range s.src.Devices() {
		if !d.IsCamera() {
			continue
		}
		out = append(out, cameraJSON{
			ID: d.DeviceID, Name: d.Name(), Slug: d.Slug(), Model: d.Model,
			Stream: "/cam/" + d.Slug() + ".ts",
		})
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(out)
}

func (s *server) stream(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	name = strings.TrimSuffix(strings.TrimSuffix(name, ".ts"), ".h264")
	d, err := tapo.FindCamera(s.src.Devices(), name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	h := s.src.Hub(d)
	if r.Method == http.MethodHead { // a probe: answer without starting the camera
		ct := "video/mp2t"
		if h.Format() == hub.FormatH264 {
			ct = "video/h264"
		}
		w.Header().Set("Content-Type", ct)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(http.StatusOK)
		return
	}
	v := h.Subscribe()
	defer v.Close()

	timer := time.NewTimer(s.opt.FirstDataTimeout)
	defer timer.Stop()
	var first []byte
	select {
	case b, ok := <-v.C:
		if !ok {
			msg := "stream ended"
			if err := v.Err(); err != nil {
				msg = err.Error()
			}
			http.Error(w, d.Name()+": "+msg, http.StatusBadGateway)
			return
		}
		first = b
	case <-timer.C:
		http.Error(w, d.Name()+": camera did not start streaming", http.StatusGatewayTimeout)
		return
	case <-r.Context().Done():
		return
	}

	ct := "video/mp2t"
	if h.Format() == hub.FormatH264 {
		ct = "video/h264"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	send := func(b []byte) bool {
		_ = rc.SetWriteDeadline(time.Now().Add(writeTimeout))
		if _, err := w.Write(b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	if !send(first) {
		return
	}
	for {
		select {
		case b, ok := <-v.C:
			if !ok || !send(b) {
				return
			}
		case <-r.Context().Done():
			return
		}
	}
}
