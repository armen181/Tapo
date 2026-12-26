package account

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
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

// renewing retries a cloud call once with a renewed session when the cloud
// rejects the current token (long-running viewers outlive tokens).
func renewing[T any](k *store.Keeper, negotiate func(context.Context, *tapo.Session) (T, error)) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		s := k.Session()
		info, err := negotiate(ctx, s)
		var apiErr *tapo.APIError
		if !errors.As(err, &apiErr) || !tapo.IsAuthError(apiErr.Code) {
			return info, err // not a session problem: renewing won't help
		}
		fresh, rerr := k.Renew(ctx, s)
		if rerr != nil {
			var zero T
			return zero, fmt.Errorf("%w; renewing the session failed: %v", err, rerr)
		}
		if fresh == s {
			return info, err // token is fine; the error stands
		}
		return negotiate(ctx, fresh)
	}
}

// hubName names a camera's hub in logs, with its quality.
func hubName(d tapo.Device, q relay.Quality) string {
	if q == relay.QualityHD {
		return d.Name() + " HD"
	}
	return d.Name() + " SD"
}

// NewManager builds one hub per camera at quality q, wired to the relay.
func NewManager(k *store.Keeper, o ManagerOptions, q relay.Quality) *hub.Manager {
	neg := o.negotiator()
	return hub.NewManager(func(d tapo.Device) *hub.Hub {
		name := hubName(d, q)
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
