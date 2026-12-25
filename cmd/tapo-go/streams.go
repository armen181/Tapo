package main

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"tapo-go/internal/hub"
	"tapo-go/internal/relay"
	"tapo-go/internal/tapo"
)

// logf prints a timestamped line to stderr.
func (a *app) logf(format string, args ...any) {
	fmt.Fprintf(a.errOut, "[%s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// negotiator applies TAPO_RELAY_CALLS (requests per negotiation).
func (a *app) negotiator() *relay.Negotiator {
	n := relay.NewNegotiator(a.cloud.HTTP)
	if v, err := strconv.Atoi(a.getenv("TAPO_RELAY_CALLS")); err == nil && v >= 1 {
		n.Calls = v
	}
	return n
}

// relayOptions applies TAPO_RELAY_LF=1 (LF line endings) and -v logging.
func (a *app) relayOptions(verbose bool, name string) relay.DialOptions {
	var o relay.DialOptions
	if a.getenv("TAPO_RELAY_LF") == "1" {
		o.LineEnd = "\n"
	}
	if verbose {
		o.OnEvent = func(msg string) { a.logf("%s: %s", name, msg) }
	}
	return o
}

// manager builds one hub per camera, wired to the real relay.
func (a *app) manager(sess *tapo.Session, verbose bool) *hub.Manager {
	neg := a.negotiator()
	return hub.NewManager(func(d tapo.Device) *hub.Hub {
		name := d.Name()
		cfg := hub.Config{
			Name: name,
			Negotiate: func(ctx context.Context) (*relay.StreamInfo, error) {
				return neg.StreamInfo(ctx, sess, d)
			},
			Dial: func(ctx context.Context, info *relay.StreamInfo, onVideo func([]byte, bool)) (hub.Upstream, error) {
				o := a.relayOptions(verbose, name)
				o.OnVideo = onVideo
				s, err := relay.Dial(ctx, info, o)
				if err != nil {
					return nil, err // never a typed-nil Upstream
				}
				return s, nil
			},
		}
		if verbose {
			cfg.Logf = a.logf
		}
		return hub.New(cfg)
	})
}

// liveSource serves the account's cameras through the manager.
type liveSource struct {
	devices []tapo.Device
	m       *hub.Manager
}

func (s liveSource) Cameras() []tapo.Device     { return s.devices }
func (s liveSource) Hub(d tapo.Device) *hub.Hub { return s.m.Hub(d) }
