// Package video turns a camera's MPEG-TS into frames for the desktop app,
// using the FFmpeg executable as a decoder.
package video

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/armen181/Tapo/internal/hub"
)

// ErrNoFFmpeg means no FFmpeg executable was found.
var ErrNoFFmpeg = errors.New("FFmpeg was not found")

// FindFFmpeg looks for FFmpeg next to the app, then on PATH, then (Windows)
// in winget's Links folder — winget changes PATH only for programs started
// after the install, so "Try again" must look there itself — then (macOS)
// in Homebrew's folders. The lookups are injected so every OS can be tested.
func FindFFmpeg(goos, exeDir string, lookPath func(string) (string, error), exists func(string) bool, getenv func(string) string) (string, error) {
	name := "ffmpeg"
	sep := "/"
	if goos == "windows" {
		name, sep = "ffmpeg.exe", `\`
	}
	if exeDir != "" {
		local := strings.TrimRight(exeDir, `/\`) + sep + name
		if goos != "windows" {
			local = filepath.ToSlash(local)
		}
		if exists(local) {
			return local, nil
		}
	}
	if p, err := lookPath("ffmpeg"); err == nil {
		return p, nil
	}
	if goos == "windows" {
		if local := getenv("LOCALAPPDATA"); local != "" {
			p := strings.TrimRight(local, `\`) + `\Microsoft\WinGet\Links\ffmpeg.exe`
			if exists(p) {
				return p, nil
			}
		}
	}
	if goos == "darwin" {
		for _, p := range []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"} {
			if exists(p) {
				return p, nil
			}
		}
	}
	hint := "install it with your package manager (e.g. apt install ffmpeg, pacman -S ffmpeg, dnf install ffmpeg)"
	switch goos {
	case "darwin":
		hint = "install it with: brew install ffmpeg"
	case "windows":
		hint = "install it with: winget install ffmpeg — or put ffmpeg.exe next to tapo-viewer.exe"
	}
	return "", fmt.Errorf("%w: %s", ErrNoFFmpeg, hint)
}

// pictureFilter makes pictures at most 1920 px wide, in the colours Go's
// YCbCr has: full range and the BT.601 matrix (HD video often says BT.709).
const pictureFilter = "scale='min(1920,iw)':-2:out_range=full:out_color_matrix=bt601"

// DecoderArgs is the FFmpeg command line (after the program name): the
// camera's stream on stdin (MPEG-TS, or raw H.264 from some cameras),
// full-range YUV 4:2:0 y4m on stdout, at most 1920 px wide.
func DecoderArgs(f hub.Format) []string {
	in := "mpegts"
	if f == hub.FormatH264 {
		in = "h264"
	}
	return []string{
		"-hide_banner", "-loglevel", "error",
		"-flags", "low_delay", // not -fflags nobuffer: with piped input it loses half the frames
		"-probesize", "1000000", "-analyzeduration", "1000000",
		"-f", in, "-i", "pipe:0",
		"-an", "-sn",
		"-vf", pictureFilter,
		"-pix_fmt", "yuv420p",
		"-f", "yuv4mpegpipe", "pipe:1",
	}
}
