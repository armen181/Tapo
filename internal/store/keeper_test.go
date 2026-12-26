package store

import (
	"context"
	"errors"
	"testing"

	"github.com/armen181/Tapo/internal/tapo"
)

var rejected = &tapo.APIError{Where: "relay request", Code: -20651, Msg: "token expired"}

func TestKeeper_RenewsRejectedToken(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "pw")
	c := &fakeCloud{devicesErr: rejected}
	k := NewKeeper(c, st, sampleSession(), "")
	old := k.Session()
	fresh, err := k.Renew(context.Background(), old)
	if err != nil || fresh.Token != "fresh" || k.Session() != fresh {
		t.Fatalf("Renew = %+v, %v", fresh, err)
	}
	if len(c.logins) != 1 || c.logins[0] != "me@x|pw|T-1" {
		t.Fatalf("logins = %v", c.logins)
	}
	if saved, _, _ := st.LoadSession(); saved.Token != "fresh" {
		t.Fatalf("renewed session not saved: %+v", saved)
	}
}

func TestKeeper_TokenStillValid(t *testing.T) {
	c := &fakeCloud{}
	k := NewKeeper(c, NewWith(newMem()), sampleSession(), "pw")
	old := k.Session()
	got, err := k.Renew(context.Background(), old)
	if err != nil || got != old || len(c.logins) != 0 {
		t.Fatalf("Renew = %p (old %p), %v, logins %v", got, old, err, c.logins)
	}
}

func TestKeeper_AlreadyRenewed(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "pw")
	c := &fakeCloud{devicesErr: rejected}
	k := NewKeeper(c, st, sampleSession(), "")
	old := k.Session()
	first, _ := k.Renew(context.Background(), old)
	second, err := k.Renew(context.Background(), old) // another camera hit the same expiry
	if err != nil || second != first || len(c.logins) != 1 {
		t.Fatalf("second Renew = %p (first %p), %v, logins %v", second, first, err, c.logins)
	}
}

func TestKeeper_InMemoryPassword(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "")
	c := &fakeCloud{devicesErr: rejected}
	k := NewKeeper(c, st, sampleSession(), "pw-run")
	if _, err := k.Renew(context.Background(), k.Session()); err != nil {
		t.Fatal(err)
	}
	if c.logins[0] != "me@x|pw-run|T-1" {
		t.Fatalf("logins = %v", c.logins)
	}
}

func TestKeeper_NoPassword(t *testing.T) {
	st := NewWith(newMem())
	_ = st.SaveSession(sampleSession(), "")
	k := NewKeeper(&fakeCloud{devicesErr: rejected}, st, sampleSession(), "")
	if _, err := k.Renew(context.Background(), k.Session()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("err = %v, want ErrSignedOut", err)
	}
}
