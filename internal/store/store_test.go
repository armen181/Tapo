package store

import (
	"errors"
	"regexp"
	"sync"
	"testing"

	"tapo-go/internal/tapo"
)

// memKeyring is an in-memory Keyring. failSet makes every Set fail, like a
// machine without a keychain service.
type memKeyring struct {
	mu      sync.Mutex
	m       map[string]string
	failSet bool
}

func newMem() *memKeyring { return &memKeyring{m: map[string]string{}} }

func (k *memKeyring) Get(service, user string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[service+"/"+user]
	if !ok {
		return "", ErrNotFound
	}
	return v, nil
}

func (k *memKeyring) Set(service, user, secret string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.failSet {
		return errors.New("no keychain service")
	}
	k.m[service+"/"+user] = secret
	return nil
}

func (k *memKeyring) Delete(service, user string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, ok := k.m[service+"/"+user]; !ok {
		return ErrNotFound
	}
	delete(k.m, service+"/"+user)
	return nil
}

var uuidV4 = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func sampleSession() *tapo.Session {
	return &tapo.Session{Username: "me@x", Token: "tok", AppServerURLV2: "https://n-aps1-wap.i.tplinkcloud.com", TerminalUUID: "T-1"}
}

func TestTerminalUUID_Stable(t *testing.T) {
	kr := newMem()
	s := NewWith(kr)
	a, err := s.TerminalUUID()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := s.TerminalUUID()
	if a != b || !uuidV4.MatchString(a) {
		t.Fatalf("uuids %q %q", a, b)
	}
	if kr.m["tapo-go/terminal-uuid"] != a {
		t.Fatalf("not persisted under tapo-go/terminal-uuid: %v", kr.m)
	}
}

func TestSaveLoad_RoundTrip(t *testing.T) {
	s := NewWith(newMem())
	if err := s.SaveSession(sampleSession(), "pw"); err != nil {
		t.Fatal(err)
	}
	got, pw, err := s.LoadSession()
	if err != nil || *got != *sampleSession() || pw != "pw" {
		t.Fatalf("LoadSession = %+v %q %v", got, pw, err)
	}
	if err := s.SaveSession(sampleSession(), ""); err != nil {
		t.Fatal(err)
	}
	if _, pw, _ = s.LoadSession(); pw != "" {
		t.Fatalf("password not removed: %q", pw)
	}
}

func TestClear_KeepsTerminalUUID(t *testing.T) {
	s := NewWith(newMem())
	id, _ := s.TerminalUUID()
	_ = s.SaveSession(sampleSession(), "pw")
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.LoadSession(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("LoadSession after Clear: %v", err)
	}
	if id2, _ := s.TerminalUUID(); id2 != id {
		t.Fatalf("terminal uuid changed %q → %q", id, id2)
	}
	if err := s.Clear(); err != nil {
		t.Fatalf("second Clear: %v", err)
	}
}
