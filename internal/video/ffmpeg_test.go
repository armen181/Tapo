package video

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/armen181/Tapo/internal/hub"
)

func TestFindFFmpeg(t *testing.T) {
	notFound := errors.New("not found")
	cases := []struct {
		name, goos, exeDir string
		onPath             string // path returned for "ffmpeg", "" = not on PATH
		files              []string
		env                map[string]string
		want, wantErr      string
	}{
		{name: "next to the app (linux)", goos: "linux", exeDir: "/opt/tapo", files: []string{"/opt/tapo/ffmpeg"}, onPath: "/usr/bin/ffmpeg", want: "/opt/tapo/ffmpeg"},
		{name: "next to the app (windows)", goos: "windows", exeDir: `C:\Tapo`, files: []string{`C:\Tapo\ffmpeg.exe`}, want: `C:\Tapo\ffmpeg.exe`},
		{name: "on PATH", goos: "linux", exeDir: "/opt/tapo", onPath: "/usr/bin/ffmpeg", want: "/usr/bin/ffmpeg"},
		{name: "homebrew arm", goos: "darwin", exeDir: "/Applications/Tapo.app/Contents/MacOS", files: []string{"/opt/homebrew/bin/ffmpeg", "/usr/local/bin/ffmpeg"}, want: "/opt/homebrew/bin/ffmpeg"},
		{name: "homebrew intel", goos: "darwin", exeDir: "/x", files: []string{"/usr/local/bin/ffmpeg"}, want: "/usr/local/bin/ffmpeg"},
		{name: "windows winget links", goos: "windows", exeDir: `C:\Tapo`, env: map[string]string{"LOCALAPPDATA": `C:\Users\me\AppData\Local`},
			files: []string{`C:\Users\me\AppData\Local\Microsoft\WinGet\Links\ffmpeg.exe`}, want: `C:\Users\me\AppData\Local\Microsoft\WinGet\Links\ffmpeg.exe`},
		{name: "windows none", goos: "windows", exeDir: `C:\Tapo`, wantErr: "winget install ffmpeg"},
		{name: "mac none", goos: "darwin", exeDir: "/x", wantErr: "brew install ffmpeg"},
		{name: "linux none", goos: "linux", exeDir: "/x", wantErr: "package manager"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			look := func(string) (string, error) {
				if c.onPath == "" {
					return "", notFound
				}
				return c.onPath, nil
			}
			exists := func(p string) bool { return slices.Contains(c.files, p) }
			got, err := FindFFmpeg(c.goos, c.exeDir, look, exists, func(k string) string { return c.env[k] })
			if c.wantErr != "" {
				if !errors.Is(err, ErrNoFFmpeg) || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("err = %v, want ErrNoFFmpeg mentioning %q", err, c.wantErr)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}
}

func TestDecoderArgs(t *testing.T) {
	for f, in := range map[hub.Format]string{hub.FormatUnknown: "mpegts", hub.FormatTS: "mpegts", hub.FormatH264: "h264"} {
		want := []string{"-hide_banner", "-loglevel", "error", "-flags", "low_delay",
			"-probesize", "1000000", "-analyzeduration", "1000000", "-f", in, "-i", "pipe:0", "-an", "-sn",
			"-vf", "scale='min(1920,iw)':-2:out_range=full:out_color_matrix=bt601", "-pix_fmt", "yuv420p", "-f", "yuv4mpegpipe", "pipe:1"}
		if got := DecoderArgs(f); !slices.Equal(got, want) {
			t.Fatalf("DecoderArgs(%v) =\n %q\nwant\n %q", f, got, want)
		}
	}
}
