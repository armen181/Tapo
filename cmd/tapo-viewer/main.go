// Command tapo-viewer is the Tapo Viewer desktop app: sign in, see your
// cameras, watch one or a 2x2 grid live. Video is decoded by FFmpeg.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/armen181/Tapo/internal/appearance"

	"gioui.org/app"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/audio"
	"github.com/armen181/Tapo/internal/events"
	"github.com/armen181/Tapo/internal/gui"
	"github.com/armen181/Tapo/internal/notify"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
	"github.com/armen181/Tapo/internal/video"
)

func main() {
	exeDir := ""
	if exe, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exe)
	}
	findFFmpeg := func() (string, error) {
		return video.FindFFmpeg(runtime.GOOS, exeDir, exec.LookPath, fileExists, os.Getenv)
	}
	ffmpeg, ffErr := findFFmpeg()

	var logf func(string, ...any)
	if os.Getenv("TAPO_DEBUG") == "1" {
		logf = func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, "[%s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
		}
	}
	client := tapo.NewClient()
	acc := account.New(client, store.New(), account.ManagerOptions{HTTP: client.HTTP, Logf: logf})
	var invalidate atomic.Pointer[func()] // the window's redraw, once it exists
	notifier := notify.Default()
	feeds := video.NewFeeds(acc, ffmpeg, filepath.Join(userDir(os.UserCacheDir), "tapo-go", "thumbs"))
	refresher := video.NewRefresher(func(d tapo.Device) video.RefreshFeed { return feeds.Get(d, relay.QualitySD) },
		10*time.Minute, 20*time.Second, time.Now)
	deps := gui.Deps{
		Account:   acc,
		Feeds:     feedsAdapter{feeds},
		Settings:  gui.LoadSettings(filepath.Join(userDir(os.UserConfigDir), "tapo-go", "settings.json")),
		FFmpegErr: ffErr,
		RetryFFmpeg: func() error {
			p, err := findFFmpeg()
			if err == nil {
				feeds.SetFFmpeg(p)
			}
			return err
		},
		SetInvalidate: func(f func()) {
			feeds.SetInvalidate(f)
			invalidate.Store(&f)
		},
		Refresher: refresher,
		Listen:    audio.NewListener(acc.HubAt, audio.NewPlayer()),
		Events: func() gui.Events {
			if e := acc.Events(); e != nil {
				return e
			}
			return nil // not a typed nil
		},
		Alerts: &alerts{acc: acc},
		Notify: func(title, body string, onClick func()) error {
			return notifier.Show(title, body, onClick)
		},
		CanNotify:  notifier.Available,
		FFmpegPath: feeds.FFmpegPath,
		OpenFolder: openFolder,
		Version:    version(),
		Appearance: appearance.Detect,
		NewClip: func(e tapo.Event) gui.Clip {
			k := acc.Keeper()
			if k == nil || e.Clip == nil {
				return nil
			}
			// The clip URL carries the session token: it goes to FFmpeg only.
			u, err := tapo.ClipURL(e.Clip, k.Session())
			if err != nil {
				return nil // shown as an event without video
			}
			return video.NewClip(feeds.FFmpegPath(), u, e.Clip.Duration, func() {
				if f := invalidate.Load(); f != nil {
					(*f)()
				}
			})
		},
		Controls: func() gui.Controls {
			if c := acc.Controls(); c != nil {
				return c
			}
			return nil // not a typed nil: the GUI checks for nil
		},
	}
	go func() {
		err := gui.Run(deps)
		refresher.Stop()
		feeds.Close() // stops every FFmpeg process
		acc.Close()   // tells the relays to stop streaming
		if err != nil {
			fmt.Fprintln(os.Stderr, "tapo-viewer:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}()
	app.Main()
}

// The GUI finds these optional methods by type assertion: make sure the
// values it gets keep them (sign-out deletes pictures; the refresher
// pauses while the window isn't drawn).
var (
	_ interface{ ClearThumbs() }          = feedsAdapter{}
	_ interface{ RetryNow() }             = (*video.Feed)(nil) // Try now
	_ interface{ SetActive(func() bool) } = (*video.Refresher)(nil)
)

// feedsAdapter makes *video.Feeds satisfy gui.Feeds.
type feedsAdapter struct{ *video.Feeds }

func (a feedsAdapter) Get(d tapo.Device, q relay.Quality) gui.Feed { return a.Feeds.Get(d, q) }

func userDir(f func() (string, error)) string {
	if d, err := f(); err == nil {
		return d
	}
	return os.TempDir()
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// alerts runs the event poller of the signed-in account (gui.Alerts).
type alerts struct {
	acc *account.Account
	mu  sync.Mutex
	p   *events.Poller
}

func (a *alerts) Start(onNew func([]tapo.Event)) {
	a.Stop()
	ev := a.acc.Events()
	if ev == nil {
		return
	}
	p := ev.Poller(30*time.Second, onNew)
	p.Start()
	a.mu.Lock()
	a.p = p
	a.mu.Unlock()
}

func (a *alerts) Stop() {
	a.mu.Lock()
	p := a.p
	a.p = nil
	a.mu.Unlock()
	if p != nil {
		p.Stop()
	}
}

// version is the module version the app was built from ("" for a
// development build).
// buildVersion is the release's version, set when building a release:
// go build -ldflags "-X main.buildVersion=v0.1.0".
var buildVersion string

// version is the app's version: the release's, else the module's (go
// install …@v0.1.0), else "" (a development build).
func version() string {
	if buildVersion != "" {
		return buildVersion
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return ""
}
