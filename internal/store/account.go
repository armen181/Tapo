package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/armen181/Tapo/internal/tapo"
)

// Cloud is the part of tapo.Client that sign-in and restore use.
type Cloud interface {
	Login(ctx context.Context, user, pass, termUUID string) (*tapo.Session, error)
	Devices(ctx context.Context, s *tapo.Session) ([]tapo.Device, error)
}

// validateTimeout keeps a dead app server from stalling startup.
const validateTimeout = 8 * time.Second

// SignIn logs in and stores the session (and the password if remember).
// If the keychain write fails, the session is still returned together with
// an error wrapping ErrNotSaved.
func SignIn(ctx context.Context, c Cloud, st *Store, user, pass string, remember bool) (*tapo.Session, error) {
	term, err := st.TerminalUUID()
	if err != nil {
		term = tapo.NewNonce()
	}
	sess, err := c.Login(ctx, user, pass, term)
	if err != nil {
		return nil, err
	}
	stored := ""
	if remember {
		stored = pass
	}
	if err := st.SaveSession(sess, stored); err != nil {
		return sess, fmt.Errorf("%w: %v", ErrNotSaved, err)
	}
	return sess, nil
}

// Restore returns the stored session, checking it against the cloud, and
// the device list fetched by that check (nil if it wasn't fetched: offline,
// or the session was renewed).
// An expired session is renewed with the stored password (what the Tapo app
// does); without one the caller must sign in again. A network failure
// keeps the stored session, so offline starts don't sign the user out; one
// while renewing an expired session is ErrOffline.
func Restore(ctx context.Context, c Cloud, st *Store) (*tapo.Session, []tapo.Device, error) {
	sess, pw, err := st.LoadSession()
	if errors.Is(err, ErrNotFound) {
		return nil, nil, ErrSignedOut
	}
	if err != nil {
		return nil, nil, err
	}
	vctx, cancel := context.WithTimeout(ctx, validateTimeout)
	devices, err := c.Devices(vctx, sess)
	cancel()
	if err == nil {
		return sess, devices, nil
	}
	var apiErr *tapo.APIError
	if !errors.As(err, &apiErr) {
		return sess, nil, nil // network trouble: keep what we have
	}
	if pw == "" {
		return nil, nil, fmt.Errorf("%w (session expired: %v)", ErrSignedOut, err)
	}
	fresh, err := c.Login(ctx, sess.Username, pw, sess.TerminalUUID)
	if err != nil {
		return nil, nil, reloginErr(err)
	}
	_ = st.SaveSession(fresh, pw) // usable now even if this fails; next start re-logs in
	return fresh, nil, nil
}

// reloginErr is why an expired session couldn't be renewed: the cloud
// refused the login (sign in again), or it couldn't be reached (try later).
func reloginErr(err error) error {
	var apiErr *tapo.APIError
	if errors.As(err, &apiErr) {
		return fmt.Errorf("%w (re-login failed: %v)", ErrSignedOut, err)
	}
	return fmt.Errorf("%w: renewing the session: %v", ErrOffline, err)
}
