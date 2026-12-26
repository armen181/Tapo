package main

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
)

func TestFindPlayer(t *testing.T) {
	notFound := errors.New("not found")
	cases := []struct {
		name     string
		override string
		goos     string
		onPath   map[string]string // command → path
		files    []string
		env      map[string]string
		wantPath string
		wantKind string
		wantErr  string
	}{
		{name: "linux mpv", goos: "linux", onPath: map[string]string{"mpv": "/usr/bin/mpv", "vlc": "/usr/bin/vlc"}, wantPath: "/usr/bin/mpv", wantKind: "mpv"},
		{name: "linux vlc only", goos: "linux", onPath: map[string]string{"vlc": "/usr/bin/vlc"}, wantPath: "/usr/bin/vlc", wantKind: "vlc"},
		{name: "mac app bundle", goos: "darwin", files: []string{"/Applications/mpv.app/Contents/MacOS/mpv"}, wantPath: "/Applications/mpv.app/Contents/MacOS/mpv", wantKind: "mpv"},
		{name: "mac homebrew", goos: "darwin", files: []string{"/opt/homebrew/bin/mpv"}, wantPath: "/opt/homebrew/bin/mpv", wantKind: "mpv"},
		{name: "mac vlc", goos: "darwin", files: []string{"/Applications/VLC.app/Contents/MacOS/VLC"}, wantPath: "/Applications/VLC.app/Contents/MacOS/VLC", wantKind: "vlc"},
		{name: "windows program files vlc", goos: "windows", env: map[string]string{"ProgramFiles": `C:\PF`}, files: []string{`C:\PF\VideoLAN\VLC\vlc.exe`}, wantPath: `C:\PF\VideoLAN\VLC\vlc.exe`, wantKind: "vlc"},
		{name: "windows mpv on PATH", goos: "windows", onPath: map[string]string{"mpv": `C:\tools\mpv.exe`}, wantPath: `C:\tools\mpv.exe`, wantKind: "mpv"},
		{name: "override mpv", override: "/x/mpv.exe", goos: "linux", wantPath: "/x/mpv.exe", wantKind: "mpv"},
		{name: "override vlc", override: `C:\Apps\VLC\vlc.exe`, goos: "windows", wantPath: `C:\Apps\VLC\vlc.exe`, wantKind: "vlc"},
		{name: "windows none", goos: "windows", env: map[string]string{"ProgramFiles": `C:\PF`}, wantErr: "winget install mpv"},
		{name: "mac none", goos: "darwin", wantErr: "brew install mpv"},
		{name: "linux none", goos: "linux", wantErr: "package manager"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			look := func(cmd string) (string, error) {
				if p, ok := c.onPath[cmd]; ok {
					return p, nil
				}
				return "", notFound
			}
			exists := func(p string) bool { return slices.Contains(c.files, p) }
			getenv := func(k string) string { return c.env[k] }
			path, kind, err := findPlayer(c.override, c.goos, look, exists, getenv)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil || path != c.wantPath || kind != c.wantKind {
				t.Fatalf("got (%q, %q, %v), want (%q, %q)", path, kind, err, c.wantPath, c.wantKind)
			}
		})
	}
}

func TestPlayerArgs(t *testing.T) {
	const url = "http://127.0.0.1:1234/cam/front-door.ts"
	ts := playerArgs("mpv", url, "Front Door", hub.FormatTS)
	if !slices.Contains(ts, "--cache=yes") || !slices.Contains(ts, "--title=Front Door") || ts[len(ts)-1] != url ||
		slices.Contains(ts, "--demuxer-lavf-format=h264") {
		t.Fatalf("mpv ts args = %v", ts)
	}
	for _, a := range ts {
		if v, ok := strings.CutPrefix(a, "--demuxer-max-bytes="); ok && v != "4MiB" {
			t.Fatalf("mpv buffers %s: after a pause it would play minutes-old video", v)
		}
	}
	raw := playerArgs("mpv", url, "Front Door", hub.FormatH264)
	if !slices.Contains(raw, "--demuxer-lavf-format=h264") || !slices.Contains(raw, "--container-fps-override=25") {
		t.Fatalf("mpv raw args = %v", raw)
	}
	vlc := playerArgs("vlc", url, "Front Door", hub.FormatH264)
	if !slices.Contains(vlc, "--demux=h264") || vlc[len(vlc)-1] != url {
		t.Fatalf("vlc raw args = %v", vlc)
	}
}

func TestStreamOutcome(t *testing.T) {
	h := hub.New(hub.Config{
		Negotiate:   func(context.Context) (*relay.StreamInfo, error) { return nil, errors.New("device offline") },
		Dial:        func(context.Context, *relay.StreamInfo, func([]byte, bool)) (hub.Upstream, error) { return nil, nil },
		MaxFailures: 1,
	})
	defer h.Close()
	v := h.Subscribe()
	for range v.C { // wait until the hub gives up
	}
	err := streamOutcome("Padest", v)
	if err == nil || !strings.Contains(err.Error(), "Padest") || !strings.Contains(err.Error(), "device offline") {
		t.Fatalf("streamOutcome = %v", err)
	}
	// Still streaming (negotiation never ends here): the user simply quit the player.
	running := hub.New(hub.Config{
		Negotiate: func(ctx context.Context) (*relay.StreamInfo, error) { <-ctx.Done(); return nil, ctx.Err() },
		Dial:      func(context.Context, *relay.StreamInfo, func([]byte, bool)) (hub.Upstream, error) { return nil, nil },
	})
	defer running.Close()
	if err := streamOutcome("Padest", running.Subscribe()); err != nil {
		t.Fatalf("streamOutcome(open viewer) = %v", err)
	}
}
