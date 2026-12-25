package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"tapo-go/internal/server"
)

func (a *app) serve(args []string) error {
	fs := a.flags("serve")
	listen := fs.String("listen", "127.0.0.1:8080", "address to listen on")
	verbose := fs.Bool("v", false, "log relay activity")
	if err := parse(fs, args); err != nil {
		return err
	}
	host, _, err := net.SplitHostPort(*listen)
	if err != nil {
		fmt.Fprintf(a.errOut, "tapo-go: bad -listen %q: %v\n", *listen, err)
		return errUsage
	}
	ctx, cancel := signalContext()
	defer cancel()
	keeper, devices, err := a.session(ctx)
	if err != nil {
		return err
	}

	key := ""
	if !isLoopback(host) {
		b := make([]byte, 16)
		_, _ = rand.Read(b)
		key = hex.EncodeToString(b)
		fmt.Fprintf(a.errOut, "warning: listening on %s makes your cameras reachable from the network.\n", *listen)
		fmt.Fprintf(a.errOut, "Every request needs the access key: ?key=%s\n", key)
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		return err
	}
	m := a.manager(keeper, *verbose)
	srv := &http.Server{
		Handler:           server.New(liveSource{devices, m}, server.Options{AccessKey: key}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	base := "http://" + ln.Addr().String()
	suffix := ""
	if key != "" {
		suffix = "?key=" + key
	}
	fmt.Fprintf(a.out, "Serving %d cameras on %s (Ctrl+C to stop)\n", len(cameras(devices)), base)
	for _, d := range cameras(devices) {
		fmt.Fprintf(a.out, "  %-24s %s/cam/%s.ts%s\n", d.Name(), base, d.Slug(), suffix)
	}

	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	// Stop the relay sessions first: that ends every stream response, so
	// the HTTP shutdown doesn't wait on endless downloads.
	m.Close()
	sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer scancel()
	_ = srv.Shutdown(sctx)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	fmt.Fprintln(a.out, "Stopped.")
	return nil
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
