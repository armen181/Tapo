// Package account holds the signed-in state shared by the desktop app and
// the CLI: the session (renewed when needed), the device list and one hub
// per camera.
package account

import (
	"context"
	"errors"
	"sync"

	"tapo-go/internal/hub"
	"tapo-go/internal/relay"
	"tapo-go/internal/store"
	"tapo-go/internal/tapo"
)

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
	devices []tapo.Device
	m       *hub.Manager
	saved   bool
}

// New returns a signed-out account.
func New(c *tapo.Client, st *store.Store, o ManagerOptions) *Account {
	return &Account{c: c, st: st, o: o}
}

// Restore signs in from the keychain. It returns store.ErrSignedOut when
// nothing is saved, or an error wrapping store.ErrKeychain.
func (a *Account) Restore(ctx context.Context) error {
	sess, err := store.Restore(ctx, a.c, a.st)
	if err != nil {
		return err
	}
	devices, err := a.c.Devices(ctx, sess)
	if err != nil {
		return err
	}
	a.set(store.NewKeeper(a.c, a.st, sess, ""), devices, true)
	return nil
}

// SignIn logs in. If the keychain can't store the session, the account is
// still signed in for this run (Status().Saved is false).
func (a *Account) SignIn(ctx context.Context, email, pass string, remember bool) error {
	sess, err := store.SignIn(ctx, a.c, a.st, email, pass, remember)
	if sess == nil {
		return err
	}
	saved := !errors.Is(err, store.ErrNotSaved)
	inMemory := ""
	if !saved || !remember {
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
	old := a.m
	a.keeper, a.devices, a.saved = k, devices, saved
	a.m = NewManager(k, a.o)
	a.mu.Unlock()
	if old != nil {
		old.Close()
	}
}

// SignOut stops every stream and forgets the saved session.
func (a *Account) SignOut() error {
	a.mu.Lock()
	m := a.m
	a.keeper, a.devices, a.m, a.saved = nil, nil, nil, false
	a.mu.Unlock()
	if m != nil {
		m.Close()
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
	return Status{SignedIn: true, Email: a.keeper.Session().Username, Saved: a.saved}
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

// Hub returns the camera's hub (nil when signed out).
func (a *Account) Hub(d tapo.Device) *hub.Hub {
	a.mu.Lock()
	m := a.m
	a.mu.Unlock()
	if m == nil {
		return nil
	}
	return m.Hub(d)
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
		return neg.StreamInfo(ctx, s, d)
	})(ctx)
}

// Options returns the relay options the account was created with.
func (a *Account) Options() ManagerOptions { return a.o }

// Close stops every stream and waits until the relays were told to stop.
func (a *Account) Close() {
	a.mu.Lock()
	m := a.m
	a.mu.Unlock()
	if m != nil {
		m.Close()
	}
}
