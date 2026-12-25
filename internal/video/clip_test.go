package video

import (
	"net/http"
	"net/http/httptest"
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
