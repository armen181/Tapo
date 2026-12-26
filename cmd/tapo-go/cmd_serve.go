package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/armen181/Tapo/internal/server"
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
	acc, err := a.signedIn(ctx, *verbose)
	if err != nil {
		return err
	}
	devices := acc.Devices()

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
	srv := &http.Server{
		Handler:           server.New(acc, server.Options{AccessKey: key}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	bases := displayBases(ln.Addr(), net.InterfaceAddrs)
	base := primaryBase(bases)
	suffix := ""
	if key != "" {
		suffix = "?key=" + key
	}
	fmt.Fprintf(a.out, "Serving %d cameras on %s (Ctrl+C to stop)\n", len(cameras(devices)), strings.Join(bases, ", "))
	for _, d := range cameras(devices) {
		fmt.Fprintf(a.out, "  %-24s %s/cam/%s.ts%s\n", d.Name(), base, d.Slug(), suffix)
	}

	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	stopServing(ln, acc.Close, srv)
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	fmt.Fprintln(a.out, "Stopped.")
	return nil
}

// stopServing stops accepting connections, then ends the relay streams
// (which ends every stream response, so the shutdown doesn't wait on
// endless downloads), then shuts the HTTP server down.
func stopServing(ln net.Listener, closeStreams func(), srv *http.Server) {
	_ = ln.Close()
	closeStreams()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

// primaryBase is the URL for the per-camera lines: the first network
// address when there is one (docker and VPN interfaces usually come after
// the LAN), else the only one.
func primaryBase(bases []string) string {
	if len(bases) > 1 {
		return bases[1]
	}
	return bases[0]
}

// displayBases are the URLs to print for a listener: its own address, or,
// when it listens on all addresses (0.0.0.0), this machine's loopback and
// network IPv4 addresses.
func displayBases(addr net.Addr, interfaceAddrs func() ([]net.Addr, error)) []string {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok || !tcp.IP.IsUnspecified() {
		return []string{"http://" + addr.String()}
	}
	port := strconv.Itoa(tcp.Port)
	out := []string{"http://" + net.JoinHostPort("127.0.0.1", port)}
	if addrs, err := interfaceAddrs(); err == nil {
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && n.IP.To4() != nil {
				out = append(out, "http://"+net.JoinHostPort(n.IP.String(), port))
			}
		}
	}
	return out
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
