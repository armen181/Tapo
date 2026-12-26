package main

import (
	"errors"
	"os"
	"strings"

	"github.com/armen181/Tapo/internal/hub"
)

// findPlayer locates mpv (preferred) or VLC. The lookups are injected so
// every OS's search order can be tested on any machine.
func findPlayer(override, goos string, lookPath func(string) (string, error), exists func(string) bool, getenv func(string) string) (path, kind string, err error) {
	if override != "" {
		return override, kindOf(override), nil
	}
	var mpvPaths, vlcPaths []string
	switch goos {
	case "darwin":
		mpvPaths = []string{"/Applications/mpv.app/Contents/MacOS/mpv", "/opt/homebrew/bin/mpv", "/usr/local/bin/mpv"}
		vlcPaths = []string{"/Applications/VLC.app/Contents/MacOS/VLC"}
	case "windows":
		for _, pf := range []string{getenv("ProgramFiles"), getenv("ProgramFiles(x86)")} {
			if pf != "" {
				mpvPaths = append(mpvPaths, pf+`\mpv\mpv.exe`)
				vlcPaths = append(vlcPaths, pf+`\VideoLAN\VLC\vlc.exe`)
			}
		}
	}
	for _, p := range []struct {
		kind  string
		paths []string
	}{{"mpv", mpvPaths}, {"vlc", vlcPaths}} {
		if found, err := lookPath(p.kind); err == nil {
			return found, p.kind, nil
		}
		for _, c := range p.paths {
			if exists(c) {
				return c, p.kind, nil
			}
		}
	}
	hint := "install mpv with your package manager (e.g. apt install mpv, pacman -S mpv)"
	switch goos {
	case "darwin":
		hint = "install it with: brew install mpv"
	case "windows":
		hint = "install it with: winget install mpv"
	}
	return "", "", errors.New("no video player found (mpv or VLC); " + hint + ", or pass -player PATH")
}

func kindOf(path string) string {
	base := path
	if i := strings.LastIndexAny(base, `/\`); i >= 0 {
		base = base[i+1:]
	}
	if strings.Contains(strings.ToLower(base), "vlc") {
		return "vlc"
	}
	return "mpv"
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// playerArgs tunes the player for a live relay stream. The mpv options
// mirror what made playback smooth in the Flutter app: a demuxer cache to
// absorb relay jitter and a long probe so joining mid-GOP still works.
func playerArgs(kind, url, title string, f hub.Format) []string {
	raw := f == hub.FormatH264
	if kind == "vlc" {
		args := []string{"--network-caching=1000", "--meta-title=" + title}
		if raw {
			args = append(args, "--demux=h264", "--h264-fps=25")
		}
		return append(args, url)
	}
	args := []string{
		"--title=" + title,
		"--force-window=immediate",
		"--cache=yes",
		"--demuxer-readahead-secs=3",
		"--demuxer-max-bytes=4MiB", // small: after a pause, playback resumes near live
		"--demuxer-lavf-analyzeduration=10",
		"--demuxer-lavf-probesize=5000000",
		"--hwdec=auto-safe",
		"--framedrop=vo",
		"--audio=no",
	}
	if raw { // raw H.264 has no timestamps
		args = append(args, "--demuxer-lavf-format=h264", "--container-fps-override=25", "--correct-pts=no")
	}
	return append(args, url)
}
