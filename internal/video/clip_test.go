package video

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func clipServer(t *testing.T) *httptest.Server {
	data := sample(t) // 4 s of video
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/clip.ts" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "video/mp2t")
		_, _ = w.Write(data)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClip_Plays(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	srv := clipServer(t)
	c := NewClip(ffmpeg, srv.URL+"/clip.ts?token=secret", 4*time.Second, func() {})
	defer c.Close()
	c.Play()
	eventually(t, 5*time.Second, "playing", func() bool { return c.State() == ClipPlaying && c.Frame() != nil })
	time.Sleep(time.Second)
	if p := c.Position(); p < 500*time.Millisecond {
		t.Fatalf("position %v after a second of playing", p)
	}
	eventually(t, 8*time.Second, "ended", func() bool { return c.State() == ClipEnded })
	if c.running() {
		t.Fatal("FFmpeg still running after the clip ended")
	}
}

func TestClip_PauseSeekClose(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	srv := clipServer(t)
	c := NewClip(ffmpeg, srv.URL+"/clip.ts", 4*time.Second, func() {})
	c.Play()
	eventually(t, 5*time.Second, "playing", func() bool { return c.State() == ClipPlaying })
	c.Pause()
	if c.running() || c.State() != ClipPaused {
		t.Fatalf("paused: running %v state %v", c.running(), c.State())
	}
	at := c.Position()
	c.Seek(2 * time.Second)
	if c.running() {
		t.Fatal("seeking while paused started FFmpeg")
	}
	if p := c.Position(); p != 2*time.Second {
		t.Fatalf("position after seek %v (was %v)", p, at)
	}
	c.Play()
	eventually(t, 5*time.Second, "playing from 2 s", func() bool { return c.State() == ClipPlaying })
	if p := c.Position(); p < 2*time.Second {
		t.Fatalf("position %v, want ≥ 2 s", p)
	}
	c.Close()
	if c.running() {
		t.Fatal("FFmpeg still running after Close")
	}
}

func TestClip_ErrorHidesURL(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	srv := clipServer(t)
	c := NewClip(ffmpeg, srv.URL+"/gone.m3u8?token=secret", 4*time.Second, func() {})
	defer c.Close()
	c.Play()
	eventually(t, 10*time.Second, "failed", func() bool { return c.State() == ClipFailed })
	if err := c.Err(); err == nil || strings.Contains(err.Error(), "http") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("error %v: must not show the clip's address", err)
	}
}

func TestClip_NoDuration(t *testing.T) {
	ffmpeg := ffmpegOrSkip(t)
	srv := clipServer(t)
	c := NewClip(ffmpeg, srv.URL+"/clip.ts", 0, func() {}) // the API gave no length
	defer c.Close()
	c.Play()
	eventually(t, 5*time.Second, "playing", func() bool { return c.State() == ClipPlaying })
	time.Sleep(time.Second)
	c.Pause()
	at := c.Position()
	if at < 500*time.Millisecond {
		t.Fatalf("position %v: it must not be capped at an unknown length", at)
	}
	c.Play()
	eventually(t, 5*time.Second, "playing again", func() bool { return c.State() == ClipPlaying })
	if p := c.Position(); p < at {
		t.Fatalf("resumed at %v, before %v (restarted from the beginning)", p, at)
	}
}

// brokenFFmpeg is a stand-in for FFmpeg that sends n frames at 10 fps and
// fails (the network broke). It writes its arguments to the file it returns.
func brokenFFmpeg(t *testing.T, n int) (path, args string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell script")
	}
	dir := t.TempDir()
	path, args = filepath.Join(dir, "ffmpeg"), filepath.Join(dir, "args")
	frame := `printf 'FRAME\nYYYYUV'; sleep 0.02` // 2x2: four Y, one U, one V
	script := "#!/bin/sh\necho \"$*\" >> '" + args + "'\nprintf 'YUV4MPEG2 W2 H2 F10:1 C420\\n'\n" +
		strings.Repeat(frame+"\n", n) + "echo 'connection reset' >&2\nexit 1\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, args
}

// Playing again after a failure in the middle of a clip goes on from there,
// and the time shown is where the picture is.
func TestClip_PlayAfterFailure(t *testing.T) {
	ffmpeg, args := brokenFFmpeg(t, 20) // 2 s of video each time
	c := NewClip(ffmpeg, "https://example.com/clip.m3u8", 10*time.Second, nil)
	defer c.Close()
	for i, want := range []time.Duration{2 * time.Second, 4 * time.Second} {
		c.Play()
		eventually(t, 10*time.Second, "failed", func() bool { return c.State() == ClipFailed })
		if p := c.Position(); p != want {
			t.Fatalf("run %d: stopped at %v, want %v", i+1, p, want)
		}
	}
	b, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	runs := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(runs) != 2 || strings.Contains(runs[0], "-ss") || !strings.Contains(runs[1], "-ss 2.000") {
		t.Fatalf("the second run must start at 2 s:\n%s", b)
	}
}
