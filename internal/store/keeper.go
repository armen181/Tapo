package store

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/armen181/Tapo/internal/tapo"
)

// Keeper holds the session of a long-running command (serve, play) and
// renews it when the cloud starts rejecting its token, by logging in again
// with the stored password, as the Tapo app does.
type Keeper struct {
	mu   sync.Mutex
	sess *tapo.Session
	c    Cloud
	st   *Store
	pass string // used when the keychain holds no password (sign-in for this run only)
}

// NewKeeper starts with sess. pass may be "" to use the stored password.
func NewKeeper(c Cloud, st *Store, sess *tapo.Session, pass string) *Keeper {
	return &Keeper{sess: sess, c: c, st: st, pass: pass}
}

// Session returns the current session.
func (k *Keeper) Session() *tapo.Session {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.sess
}

// Renew is called after a request made with used failed with a cloud error.
// If another caller already renewed, it returns the newer session. If the
// token still works, it returns used (the failure had another cause).
// Otherwise it logs in again and returns (and saves) the new session.
func (k *Keeper) Renew(ctx context.Context, used *tapo.Session) (*tapo.Session, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.sess != used {
		return k.sess, nil
	}
	vctx, cancel := context.WithTimeout(ctx, validateTimeout)
	_, err := k.c.Devices(vctx, used)
	cancel()
	var apiErr *tapo.APIError
	if !errors.As(err, &apiErr) {
		return used, nil // token fine (or the network is down): nothing to renew
	}
	pass := k.pass
	if pass == "" {
		_, pass, _ = k.st.LoadSession()
	}
	if pass == "" {
		return nil, fmt.Errorf("%w (session expired: %v)", ErrSignedOut, err)
	}
	fresh, err := k.c.Login(ctx, used.Username, pass, used.TerminalUUID)
	if err != nil {
		return nil, fmt.Errorf("%w (re-login failed: %v)", ErrSignedOut, err)
	}
	if k.pass == "" {
		_ = k.st.SaveSession(fresh, pass) // best effort; the new session works either way
	}
	k.sess = fresh
	return fresh, nil
}
