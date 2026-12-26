package main

import (
	"fmt"
	"net"
	"net/http"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/server"
	"github.com/armen181/Tapo/internal/tapo"
)

const firstDataTimeout = 30 * time.Second

func (a *app) play(args []string) error {
	fs := a.flags("play")
	player := fs.String("player", "", "path to mpv or VLC (default: search)")
	verbose := fs.Bool("v", false, "log relay activity")
	if err := parse(fs, args); err != nil {
		return err
	}
	query := strings.Join(fs.Args(), " ")
	if query == "" {
		fmt.Fprintln(a.errOut, `usage: tapo-go play [-player PATH] [-v] <camera>`)
		return errUsage
	}
	path, kind, err := findPlayer(*player, runtime.GOOS, exec.LookPath, fileExists, a.getenv)
	if err != nil {
		return err
	}
	ctx, cancel := signalContext()
	defer cancel()
	acc, err := a.signedIn(ctx, *verbose)
	if err != nil {
		return err
	}
	defer acc.Close() // last: waits for the relay stop-preview
	d, err := tapo.FindCamera(acc.Devices(), query)
	if err != nil {
		return err
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: server.New(acc, server.Options{})}
	go srv.Serve(ln)
	defer srv.Close()

	// Hold the stream open while the player starts, and learn its format.
	h := acc.Hub(d)
	hold := h.Subscribe()
	defer hold.Close()
	fmt.Fprintf(a.out, "Connecting to %s…\n", d.Name())
	select {
	case _, ok := <-hold.C:
		if !ok {
			return fmt.Errorf("%s: %v", d.Name(), hold.Err())
		}
	case <-time.After(firstDataTimeout):
		return fmt.Errorf("%s: camera did not start streaming within %v", d.Name(), firstDataTimeout)
	case <-ctx.Done():
		return nil
	}
	go func() {
		for range hold.C { // keep draining until the hub closes
		}
	}()

	ext := "ts"
	if h.Format() == hub.FormatH264 {
		ext = "h264"
	}
	url := fmt.Sprintf("http://%s/cam/%s.%s", ln.Addr(), d.Slug(), ext)
	cmd := exec.Command(path, playerArgs(kind, url, d.Name(), h.Format())...)
	cmd.Stdout, cmd.Stderr = a.out, a.errOut
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", path, err)
	}
	fmt.Fprintf(a.out, "Playing %s in %s (stream: %s)\n", d.Name(), kind, url)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-done:
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-done
	}
	if err := streamOutcome(d.Name(), hold); err != nil {
		return err // e.g. the camera went offline mid-stream
	}
	fmt.Fprintln(a.out, "Stopped.")
	return nil
}

// streamOutcome reports why the hub ended the stream, or nil if it didn't
// (the user quit the player or pressed Ctrl+C).
func streamOutcome(name string, hold *hub.Viewer) error {
	if err := hold.Err(); err != nil {
		return fmt.Errorf("%s: stream ended: %w", name, err)
	}
	return nil
}
