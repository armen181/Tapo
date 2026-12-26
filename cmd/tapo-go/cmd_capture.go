package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/tapo"
)

func (a *app) capture(args []string) error {
	fs := a.flags("capture")
	seconds := fs.Int("seconds", 30, "how long to record")
	out := fs.String("out", "", "output file (default captures/tapo-capture-<camera>-<time>.bin)")
	verbose := fs.Bool("v", false, "log relay activity")
	if err := parse(fs, args); err != nil {
		return err
	}
	query := strings.Join(fs.Args(), " ")
	if query == "" || *seconds <= 0 {
		fmt.Fprintln(a.errOut, `usage: tapo-go capture [-seconds N] [-out FILE] [-v] <camera>`)
		return errUsage
	}
	ctx, cancel := signalContext()
	defer cancel()
	acc, err := a.signedIn(ctx, *verbose)
	if err != nil {
		return err
	}
	defer acc.Close()
	d, err := tapo.FindCamera(acc.Devices(), query)
	if err != nil {
		return err
	}
	path := *out
	if path == "" {
		path = filepath.Join("captures", fmt.Sprintf("tapo-capture-%s-%s.bin", d.Slug(), time.Now().Format("20060102-150405")))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	fmt.Fprintf(a.out, "Negotiating a relay stream for %s…\n", d.Name())
	info, err := acc.StreamInfo(ctx, d)
	if err != nil {
		return err
	}
	var video atomic.Int64
	var sawTS atomic.Bool
	o := acc.Options().DialOptions(d.Name())
	o.Raw = f
	o.OnVideo = func(b []byte, ts bool) {
		video.Add(int64(len(b)))
		if ts {
			sawTS.Store(true)
		}
	}
	cctx, ccancel := context.WithTimeout(ctx, time.Duration(*seconds)*time.Second)
	defer ccancel()
	s, err := relay.Dial(cctx, info, o)
	if err != nil {
		return err
	}
	fmt.Fprintf(a.out, "Recording for up to %ds (Ctrl+C to stop)…\n", *seconds)
	<-s.Done()
	<-s.ReadDone() // the last read and its callbacks are finished
	fmt.Fprintf(a.out, "wrote %d bytes to %s (video %d bytes, ts=%v)\n", s.BytesReceived(), path, video.Load(), sawTS.Load())
	if err := s.Err(); err != nil && !errors.Is(err, relay.ErrClosed) {
		return fmt.Errorf("relay ended early: %w", err)
	}
	return nil
}
