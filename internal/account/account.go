// Package account holds the signed-in state shared by the desktop app and
// the CLI: the session (renewed when needed), the device list and one hub
// per camera.
package account

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/armen181/Tapo/internal/camctl"
	"github.com/armen181/Tapo/internal/events"
	"github.com/armen181/Tapo/internal/hub"
	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
)

// ErrOffline means the Tapo cloud couldn't be reached (the saved session
// may still be fine): retry later instead of asking to sign in again.
var ErrOffline = store.ErrOffline

// Status is what the UI shows about the account.
type Status struct {
	SignedIn bool
	Email    string
	Saved    bool // the session is in the system keychain
}

// Account is the signed-in (or signed-out) state.
type Account struct {
	c  *tapo.Client
	st *store.Store
	o  ManagerOptions

	mu      sync.Mutex
	keeper  *store.Keeper
	email   string // cached: Status must never wait on the keeper's renewal lock
	devices []tapo.Device
	ms      map[relay.Quality]*hub.Manager // one hub manager per quality
	ctl     *camctl.Controls
	ev      *events.Service
	saved   bool
}

// New returns a signed-out account.
func New(c *tapo.Client, st *store.Store, o ManagerOptions) *Account {
	return &Account{c: c, st: st, o: o}
}

// Restore signs in from the keychain. It returns store.ErrSignedOut when
// nothing is saved, or an error wrapping store.ErrKeychain or ErrOffline.
func (a *Account) Restore(ctx context.Context) error {
	sess, devices, err := store.Restore(ctx, a.c, a.st)
	if err != nil {
		return err
	}
	if devices == nil { // the check didn't get the list (renewed, or offline)
		devices, err = a.c.Devices(ctx, sess)
	}
	if err != nil {
		var apiErr *tapo.APIError
		if !errors.As(err, &apiErr) {
			return fmt.Errorf("%w: %v", ErrOffline, err)
		}
		return err
	}
	a.set(store.NewKeeper(a.c, a.st, sess, ""), devices, true)
	return nil
}

// SignIn logs in. With remember the session (and password, for renewal) go
// to the keychain; if that fails the account is still signed in for this
// run (Status().Saved is false). Without remember nothing is kept: the next
// launch asks again, and any previously saved session is forgotten.
func (a *Account) SignIn(ctx context.Context, email, pass string, remember bool) error {
	var sess *tapo.Session
	var err error
	saved := false
	if remember {
		sess, err = store.SignIn(ctx, a.c, a.st, email, pass, true)
		if sess == nil {
			return err
		}
		saved = !errors.Is(err, store.ErrNotSaved)
	} else {
		term, terr := a.st.TerminalUUID()
		if terr != nil {
			term = tapo.NewNonce()
		}
		if sess, err = a.c.Login(ctx, email, pass, term); err != nil {
			return err
		}
		_ = a.st.Clear()
	}
	inMemory := ""
	if !saved {
		inMemory = pass // not in the keychain: keep it to renew the session this run
	}
	devices, err := a.c.Devices(ctx, sess)
	if err != nil {
		return err
	}
	a.set(store.NewKeeper(a.c, a.st, sess, inMemory), devices, saved)
	return nil
}

func (a *Account) set(k *store.Keeper, devices []tapo.Device, saved bool) {
	a.mu.Lock()
	old, oldKeeper := a.ms, a.keeper
	a.keeper, a.devices, a.saved = k, devices, saved
	a.email = k.Session().Username
	a.ctl = camctl.New(a.c, k)
	a.ev = events.New(a.c, k, time.Now)
	a.ms = map[relay.Quality]*hub.Manager{
		relay.QualityHD: NewManager(k, a.o, relay.QualityHD),
		relay.QualitySD: NewManager(k, a.o, relay.QualitySD),
	}
	a.mu.Unlock()
	if oldKeeper != nil {
		oldKeeper.Close()
	}
	closeAll(old)
}

// Controls is the camera control client (nil when signed out).
func (a *Account) Controls() *camctl.Controls {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ctl
}

// Events is the cloud event service (nil when signed out).
func (a *Account) Events() *events.Service {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ev
}

// Refresh re-fetches the device list (renamed or added cameras). On error
// the old list stays.
func (a *Account) Refresh(ctx context.Context) error {
	k := a.Keeper()
	if k == nil {
		return store.ErrSignedOut
	}
	devices, err := renewing(k, a.c.Devices)(ctx) // a long-open app outlives its token
	if err != nil {
		return err
	}
	a.mu.Lock()
	if a.keeper == k {
		a.devices = devices
	}
	a.mu.Unlock()
	return nil
}

// LastEmail is the email of the session saved in the keychain, even an
// expired one ("" when none): it prefills the sign-in form. It reads the
// keychain, so call it off the UI goroutine.
func (a *Account) LastEmail() string {
	if s, _, err := a.st.LoadSession(); err == nil && s != nil {
		return s.Username
	}
	return ""
}

// SignOut stops every stream and forgets the saved session.
func (a *Account) SignOut() error {
	a.mu.Lock()
	ms, k := a.ms, a.keeper
	a.keeper, a.devices, a.ms, a.saved, a.email, a.ctl, a.ev = nil, nil, nil, false, "", nil, nil
	a.mu.Unlock()
	closeAll(ms)
	if k != nil {
		k.Close() // a renewal on its way mustn't save the session again
	}
	return a.st.Clear()
}

// Status reports whether the account is signed in.
func (a *Account) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.keeper == nil {
		return Status{}
	}
	return Status{SignedIn: true, Email: a.email, Saved: a.saved}
}

// Devices returns every device on the account (nil when signed out).
func (a *Account) Devices() []tapo.Device {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]tapo.Device(nil), a.devices...)
}

// Cameras returns the cameras only.
func (a *Account) Cameras() []tapo.Device {
	var out []tapo.Device
	for _, d := range a.Devices() {
		if d.IsCamera() {
			out = append(out, d)
		}
	}
	return out
}

// Keeper returns the session keeper (nil when signed out).
func (a *Account) Keeper() *store.Keeper {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.keeper
}

// HubAt returns the camera's hub at quality q (nil when signed out).
func (a *Account) HubAt(d tapo.Device, q relay.Quality) *hub.Hub {
	a.mu.Lock()
	m := a.ms[q]
	a.mu.Unlock()
	if m == nil {
		return nil
	}
	return m.Hub(d)
}

// Hub returns the camera's SD hub (the CLI's stream).
func (a *Account) Hub(d tapo.Device) *hub.Hub { return a.HubAt(d, relay.QualitySD) }

// closeAll stops every hub of every quality (waits for stop-preview).
func closeAll(ms map[relay.Quality]*hub.Manager) {
	var wg sync.WaitGroup
	for _, m := range ms {
		wg.Add(1)
		go func() { defer wg.Done(); m.Close() }()
	}
	wg.Wait()
}

// StreamInfo negotiates a relay stream for d, renewing the session if the
// cloud rejects it (used by `tapo-go capture`).
func (a *Account) StreamInfo(ctx context.Context, d tapo.Device) (*relay.StreamInfo, error) {
	k := a.Keeper()
	if k == nil {
		return nil, store.ErrSignedOut
	}
	neg := a.o.negotiator()
	return renewing(k, func(ctx context.Context, s *tapo.Session) (*relay.StreamInfo, error) {
		return neg.StreamInfo(ctx, s, d, relay.QualitySD)
	})(ctx)
}

// Options returns the relay options the account was created with.
func (a *Account) Options() ManagerOptions { return a.o }

// Close stops every stream and waits until the relays were told to stop.
func (a *Account) Close() {
	a.mu.Lock()
	ms := a.ms
	a.mu.Unlock()
	closeAll(ms)
}
