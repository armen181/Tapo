package store

import (
	"context"
	"errors"
	"testing"

	"github.com/armen181/Tapo/internal/tapo"
)

type fakeCloud struct {
	devicesErr error
	loginErr   error
	logins     []string // "user|pass|term"
	devices    int
}

func (f *fakeCloud) Login(_ context.Context, user, pass, term string) (*tapo.Session, error) {
	f.logins = append(f.logins, user+"|"+pass+"|"+term)
	if f.loginErr != nil {
		return nil, f.loginErr
	}
	return &tapo.Session{Username: user, Token: "fresh", AppServerURLV2: "https://n-aps1-wap.i.tplinkcloud.com", TerminalUUID: term}, nil
}

func (f *fakeCloud) Devices(context.Context, *tapo.Session) ([]tapo.Device, error) {
	f.devices++
	return nil, f.devicesErr
}

func TestRestore_NoSession(t *testing.T) {
	_, _, err := Restore(context.Background(), &fakeCloud{}, NewWith(newMem()))
	if !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}

func TestRestore_Valid(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "pw")
	c := &fakeCloud{}
	s, _, err := Restore(context.Background(), c, st)
	if err != nil || s.Token != "tok" || len(c.logins) != 0 || c.devices != 1 {
		t.Fatalf("Restore = %+v %v (logins %v)", s, err, c.logins)
	}
}

func TestRestore_ExpiredWithPassword(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "pw")
	c := &fakeCloud{devicesErr: &tapo.APIError{Where: "getDeviceListByPage", Code: -20651, Msg: "token expired"}}
	s, _, err := Restore(context.Background(), c, st)
	if err != nil || s.Token != "fresh" {
		t.Fatalf("Restore = %+v %v", s, err)
	}
	if len(c.logins) != 1 || c.logins[0] != "me@x|pw|T-1" {
		t.Fatalf("logins = %v", c.logins)
	}
	if saved, pw, _ := st.LoadSession(); saved.Token != "fresh" || pw != "pw" {
		t.Fatalf("refreshed session not saved: %+v %q", saved, pw)
	}
}

func TestRestore_ExpiredNoPassword(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "")
	c := &fakeCloud{devicesErr: &tapo.APIError{Code: -20651}}
	if _, _, err := Restore(context.Background(), c, st); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v", err)
	}
}

func TestRestore_NetworkError(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "pw")
	c := &fakeCloud{devicesErr: errors.New("dial tcp: i/o timeout")}
	s, _, err := Restore(context.Background(), c, st)
	if err != nil || s.Token != "tok" || len(c.logins) != 0 {
		t.Fatalf("Restore = %+v %v (logins %v)", s, err, c.logins)
	}
}

func TestSignIn_NoRemember(t *testing.T) {
	st := NewWith(newMem())
	s, err := SignIn(context.Background(), &fakeCloud{}, st, "me@x", "pw", false)
	if err != nil || s == nil {
		t.Fatalf("SignIn = %v %v", s, err)
	}
	saved, pw, err := st.LoadSession()
	if err != nil || saved.Token != "fresh" || pw != "" {
		t.Fatalf("stored = %+v %q %v", saved, pw, err)
	}
}

func TestSignIn_UsesStoredTerminalUUID(t *testing.T) {
	st := NewWith(newMem())
	id, _ := st.TerminalUUID()
	c := &fakeCloud{}
	if _, err := SignIn(context.Background(), c, st, "me@x", "pw", true); err != nil {
		t.Fatal(err)
	}
	if c.logins[0] != "me@x|pw|"+id {
		t.Fatalf("login = %q, want terminal %s", c.logins[0], id)
	}
}

func TestSignIn_KeychainFailure(t *testing.T) {
	kr := newMem()
	kr.failSet = true
	s, err := SignIn(context.Background(), &fakeCloud{}, NewWith(kr), "me@x", "pw", true)
	if s == nil || !errors.Is(err, ErrNotSaved) {
		t.Fatalf("SignIn = %v %v; want session and ErrNotSaved", s, err)
	}
}

func TestSignIn_LoginError(t *testing.T) {
	c := &fakeCloud{loginErr: &tapo.APIError{Code: -20601, Msg: "wrong pw"}}
	s, err := SignIn(context.Background(), c, NewWith(newMem()), "me@x", "bad", true)
	if s != nil || err == nil {
		t.Fatalf("SignIn = %v %v", s, err)
	}
}
