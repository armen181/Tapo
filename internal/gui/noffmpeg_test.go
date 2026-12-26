package gui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/armen181/Tapo/internal/video"
)

func TestUI_NoFFmpegScreen(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	retryErr := fmt.Errorf("%w: install it with: winget install ffmpeg", video.ErrNoFFmpeg)
	u := NewUI(Deps{
		Account:     a,
		Feeds:       newFakeFeeds(),
		Settings:    LoadSettings(t.TempDir() + "/s.json"),
		FFmpegErr:   fmt.Errorf("%w: install it with: winget install ffmpeg", video.ErrNoFFmpeg),
		RetryFFmpeg: func() error { return retryErr },
		Now:         time.Now,
	})
	u.Start()
	u.Drain()
	if u.Screen() != ScreenNoFFmpeg {
		t.Fatalf("screen = %v", u.Screen())
	}
	retryErr = errors.Join(video.ErrNoFFmpeg, errors.New("still missing"))
	u.RetryFFmpeg()
	u.Drain()
	if u.Screen() != ScreenNoFFmpeg || !strings.Contains(u.ff.err.Error(), "still missing") {
		t.Fatalf("screen %v err %v", u.Screen(), u.ff.err)
	}
	retryErr = nil
	u.RetryFFmpeg()
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("after a successful retry: screen %v", u.Screen())
	}
}

func TestScreens_NoFFmpeg(t *testing.T) {
	u := NewUI(Deps{Account: newFakeAccount(2), Feeds: newFakeFeeds(), Settings: LoadSettings(t.TempDir() + "/s.json"),
		FFmpegErr:   fmt.Errorf("%w: install it with: winget install ffmpeg — or put ffmpeg.exe next to tapo-viewer.exe", video.ErrNoFFmpeg),
		RetryFFmpeg: func() error { return nil }, Now: time.Now})
	u.Start()
	shoot(t, u, 800, 600, "noffmpeg-800")
	shoot(t, u, 400, 700, "noffmpeg-400")
}
