// Package store keeps the Tapo session, password and terminal id in the OS
// keychain (Secret Service on Linux, Keychain on macOS, Credential Manager on
// Windows), so the user signs in once.
package store

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/zalando/go-keyring"

	"github.com/armen181/Tapo/internal/tapo"
)

// Service is the keychain service name for every entry.
const Service = "tapo-go"

const (
	keyTerminal = "terminal-uuid"
	keySession  = "session"
	keyPassword = "password"
)

var (
	// ErrNotFound means the keychain has no such entry.
	ErrNotFound = errors.New("store: not found")
	// ErrSignedOut means there is no usable session.
	ErrSignedOut = errors.New("not signed in: run `tapo-go login`")
	// ErrOffline means the Tapo cloud couldn't be reached (the saved session
	// may still be fine): retry later instead of asking to sign in again.
	ErrOffline = errors.New("can't reach the Tapo cloud")
	// ErrNotSaved means sign-in worked but the keychain write failed.
	ErrNotSaved = errors.New("could not save to the system keychain")
	// ErrKeychain means the system keychain can't be used at all (e.g. no
	// Secret Service on a headless Linux box).
	ErrKeychain = errors.New("system keychain unavailable")
)

// Keyring is the subset of github.com/zalando/go-keyring the store needs.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

// Store reads and writes the app's keychain entries.
type Store struct{ kr Keyring }

// New returns a store backed by the OS keychain.
func New() *Store { return &Store{kr: osKeyring{}} }

// NewWith returns a store backed by kr (tests).
func NewWith(kr Keyring) *Store { return &Store{kr: kr} }

type osKeyring struct{}

func (osKeyring) Get(service, user string) (string, error) {
	v, err := keyring.Get(service, user)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", ErrNotFound
	}
	return v, err
}

func (osKeyring) Set(service, user, secret string) error { return keyring.Set(service, user, secret) }

func (osKeyring) Delete(service, user string) error {
	err := keyring.Delete(service, user)
	if errors.Is(err, keyring.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

// TerminalUUID returns this install's terminal id, creating it on first use.
func (s *Store) TerminalUUID() (string, error) {
	v, err := s.kr.Get(Service, keyTerminal)
	if err == nil && v != "" {
		return v, nil
	}
	if err != nil && !errors.Is(err, ErrNotFound) {
		return "", keychainErr(err)
	}
	v = tapo.NewNonce()
	if err := s.kr.Set(Service, keyTerminal, v); err != nil {
		return "", keychainErr(err)
	}
	return v, nil
}

// SaveSession stores the session; an empty password removes a stored one.
func (s *Store) SaveSession(sess *tapo.Session, password string) error {
	raw, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	// Windows keeps at most 2560 bytes per secret (macOS about 3000 with the
	// names): refuse up front rather than store half of it.
	if n := max(len(raw), len(password)); n > maxSecret {
		return fmt.Errorf("session too large for the system keychain (%d bytes, limit %d)", n, maxSecret)
	}
	if err := s.kr.Set(Service, keySession, string(raw)); err != nil {
		return err
	}
	if password != "" {
		return s.kr.Set(Service, keyPassword, password)
	}
	if err := s.kr.Delete(Service, keyPassword); err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	return nil
}

// maxSecret is the largest secret every system keychain accepts.
const maxSecret = 2560

// LoadSession returns the stored session and password ("" if none).
func (s *Store) LoadSession() (*tapo.Session, string, error) {
	raw, err := s.kr.Get(Service, keySession)
	if errors.Is(err, ErrNotFound) {
		return nil, "", err
	}
	if err != nil {
		return nil, "", keychainErr(err)
	}
	var sess tapo.Session
	if err := json.Unmarshal([]byte(raw), &sess); err != nil {
		return nil, "", fmt.Errorf("store: stored session is corrupt: %w", err)
	}
	pw, err := s.kr.Get(Service, keyPassword)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return nil, "", keychainErr(err)
	}
	return &sess, pw, nil
}

func keychainErr(err error) error { return fmt.Errorf("%w (%v)", ErrKeychain, err) }

// Clear removes the session and password; the terminal id stays.
func (s *Store) Clear() error {
	for _, k := range []string{keySession, keyPassword} {
		if err := s.kr.Delete(Service, k); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}
