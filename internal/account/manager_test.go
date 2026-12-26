package account

import (
	"context"
	"testing"

	"github.com/armen181/Tapo/internal/relay"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/tapo"
)

// expiringCloud rejects the token "tok" and hands out "fresh" on login.
type expiringCloud struct{ logins int }

func (c *expiringCloud) Login(_ context.Context, user, _, term string) (*tapo.Session, error) {
	c.logins++
	return &tapo.Session{Username: user, Token: "fresh", TerminalUUID: term}, nil
}

func (c *expiringCloud) Devices(_ context.Context, s *tapo.Session) ([]tapo.Device, error) {
	if s.Token == "tok" {
		return nil, &tapo.APIError{Code: -20651, Msg: "token expired"}
	}
	return nil, nil
}

func TestRenewing_RetriesWithFreshToken(t *testing.T) {
	c := &expiringCloud{}
	k := store.NewKeeper(c, store.NewWith(newMem()),
		&tapo.Session{Username: "me@x", Token: "tok", TerminalUUID: "T-1"}, "pw")
	var tokens []string
	negotiate := renewing(k, func(_ context.Context, s *tapo.Session) (*relay.StreamInfo, error) {
		tokens = append(tokens, s.Token)
		if s.Token == "tok" {
			return nil, &tapo.APIError{Where: "relay request", Code: -20651, Msg: "token expired"}
		}
		return &relay.StreamInfo{AuthToken: s.Token}, nil
	})
	info, err := negotiate(context.Background())
	if err != nil || info.AuthToken != "fresh" || c.logins != 1 {
		t.Fatalf("info %+v err %v logins %d", info, err, c.logins)
	}
	if len(tokens) != 2 || tokens[0] != "tok" || tokens[1] != "fresh" {
		t.Fatalf("tokens used = %v", tokens)
	}
}

func TestHubName(t *testing.T) {
	d := tapo.Device{Alias: "Padest"}
	if hd, sd := hubName(d, relay.QualityHD), hubName(d, relay.QualitySD); hd != "Padest HD" || sd != "Padest SD" {
		t.Fatalf("hub names %q / %q: logs can't tell the qualities apart", hd, sd)
	}
}
