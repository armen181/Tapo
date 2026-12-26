package gui

import (
	"os"
	"testing"

	"gioui.org/io/key"
)

func TestSignIn_FocusOrder(t *testing.T) {
	u := signInUI(t)
	s := &u.signin
	var x routed
	for i := 0; i < 3; i++ { // the email field takes the focus by itself
		x.frame(u, 800, 700)
	}
	if !u.typing {
		t.Fatal("the email field should have the focus")
	}
	x.r.MoveFocus(key.FocusForward) // password
	x.frame(u, 800, 700)
	x.frame(u, 800, 700)
	if !u.typing || u.ringTag != nil {
		t.Fatalf("2nd stop: typing %v ring %v (the password field)", u.typing, u.ringTag)
	}
	for _, want := range []any{&s.showPass, &s.rememberBtn, &s.submit} {
		x.r.MoveFocus(key.FocusForward)
		x.frame(u, 800, 700)
		x.frame(u, 800, 700)
		if u.ringTag != want {
			t.Fatalf("ring on %v, want %v", u.ringTag, want)
		}
	}
}

func TestSignIn_EnterSubmitsFromPassword(t *testing.T) {
	u := signInUI(t)
	a := u.d.Account.(*fakeAccount)
	u.signin.email.SetText("me@example.com")
	u.signin.focused = true // keep the focus where the test puts it
	var x routed
	x.frame(u, 800, 700)
	x.r.MoveFocus(key.FocusForward) // email
	x.frame(u, 800, 700)
	x.r.MoveFocus(key.FocusForward) // password
	x.frame(u, 800, 700)
	u.signin.password.SetText("secret")
	x.r.Queue(key.Event{Name: key.NameReturn, State: key.Press})
	x.frame(u, 800, 700)
	u.Drain()
	if n := countCalls(a, "signin me@example.com remember"); n != 1 {
		t.Fatalf("sign-in calls %d, want 1 (Enter in the password field submits)", n)
	}
}

func TestSignIn_RememberToggles(t *testing.T) {
	u := signInUI(t)
	frame(u, 800, 700)
	u.signin.rememberBtn.Click()
	frame(u, 800, 700)
	if u.signin.remember {
		t.Fatal("Stay signed in didn't turn off")
	}
}

func TestNoOldWidgets(t *testing.T) {
	// The old ad-hoc styles are gone: every screen uses the kit.
	for _, f := range []string{"widgets.go", "theme.go"} {
		if _, err := os.Stat(f); err == nil {
			t.Errorf("%s still exists", f)
		}
	}
}
