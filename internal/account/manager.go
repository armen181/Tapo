package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"tapo-go/internal/hub"
	"tapo-go/internal/relay"
	"tapo-go/internal/store"
	"tapo-go/internal/tapo"
)

// ManagerOptions wires hubs to the relay.
type ManagerOptions struct {
	HTTP       *http.Client
	RelayCalls int  // requests per negotiation (TAPO_RELAY_CALLS); 0 = default
	RelayLF    bool // LF request-head line endings (TAPO_RELAY_LF=1)
	Logf       func(format string, args ...any)
}

// DialOptions returns the relay options for one camera.
func (o ManagerOptions) DialOptions(name string) relay.DialOptions {
	var d relay.DialOptions
	if o.RelayLF {
		d.LineEnd = "\n"
	}
	if o.Logf != nil {
		d.OnEvent = func(msg string) { o.Logf("%s: %s", name, msg) }
	}
	return d
}

func (o ManagerOptions) negotiator() *relay.Negotiator {
	n := relay.NewNegotiator(o.HTTP)
	if o.RelayCalls >= 1 {
		n.Calls = o.RelayCalls
	}
	return n
}

// renewing retries a negotiation once with a renewed session when the cloud
// rejects the current token (long-running viewers outlive tokens).
func renewing(k *store.Keeper, negotiate func(context.Context, *tapo.Session) (*relay.StreamInfo, error)) func(context.Context) (*relay.StreamInfo, error) {
	return func(ctx context.Context) (*relay.StreamInfo, error) {
		s := k.Session()
		info, err := negotiate(ctx, s)
		var apiErr *tapo.APIError
		if !errors.As(err, &apiErr) {
			return info, err
		}
		fresh, rerr := k.Renew(ctx, s)
		if rerr != nil {
			return nil, fmt.Errorf("%w; renewing the session failed: %v", err, rerr)
		}
		if fresh == s {
			return info, err // token is fine; the error stands
		}
		return negotiate(ctx, fresh)
	}
}

// NewManager builds one hub per camera at quality q, wired to the relay.
func NewManager(k *store.Keeper, o ManagerOptions, q relay.Quality) *hub.Manager {
	neg := o.negotiator()
	return hub.NewManager(func(d tapo.Device) *hub.Hub {
		name := d.Name()
		return hub.New(hub.Config{
			Name: name,
			Negotiate: renewing(k, func(ctx context.Context, s *tapo.Session) (*relay.StreamInfo, error) {
				return neg.StreamInfo(ctx, s, d, q)
			}),
			Dial: func(ctx context.Context, info *relay.StreamInfo, onVideo func([]byte, bool)) (hub.Upstream, error) {
				opt := o.DialOptions(name)
				opt.OnVideo = onVideo
				s, err := relay.Dial(ctx, info, opt)
				if err != nil {
					return nil, err // never a typed-nil Upstream
				}
				return s, nil
			},
			Logf: o.Logf,
		})
	})
}
