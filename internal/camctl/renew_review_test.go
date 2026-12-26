package camctl

import (
	"context"
	"testing"

	"github.com/armen181/Tapo/internal/tapo"
)

type expiredThings struct{ *fakeCloud }

func (c expiredThings) Things(ctx context.Context, s *tapo.Session, iot string) ([]tapo.Thing, error) {
	if s.Token == "tok" { // the expired one
		return nil, &tapo.APIError{Where: "things", Code: -5001, Msg: "session expired"}
	}
	return c.fakeCloud.Things(ctx, s, iot)
}

func TestReview_LoadRenews(t *testing.T) {
	_, c, k := setup()
	ctl := New(expiredThings{c}, k)
	_, err := ctl.Status(context.Background(), cam)
	t.Logf("err=%v renewed=%d", err, k.renewed)
	if err != nil {
		t.Errorf("first control call with an expired token failed instead of renewing: %v", err)
	}
}
