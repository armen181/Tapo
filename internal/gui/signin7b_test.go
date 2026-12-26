package gui

import (
	"image"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

func signInScreen(t *testing.T) *UI {
	t.Helper()
	u, _ := newTestUI(t, newFakeAccount(2))
	u.Start()
	u.Drain()
	if u.Screen() != ScreenSignIn {
		t.Fatalf("screen %v", u.Screen())
	}
	return u
}

func TestSignIn_ShakesOnError(t *testing.T) {
	u := signInScreen(t)
	u.d.Settings.ReduceMotion = false
	var x routed
	x.advance(0)
	x.frame(u, 1280, 800)
	u.submitSignIn() // empty fields: an error
	x.frame(u, 1280, 800)
	x.advance(50 * time.Millisecond)
	x.frame(u, 1280, 800)
	if u.signin.shakeX == 0 {
		t.Fatal("the card didn't shake 50 ms after the error")
	}
	x.advance(400 * time.Millisecond)
	x.frame(u, 1280, 800)
	if u.signin.shakeX != 0 {
		t.Fatalf("still shaking after 450 ms (offset %d)", u.signin.shakeX)
	}
}

func TestSignIn_AmbientStillWithReduceMotion(t *testing.T) {
	u := signInScreen(t)
	frame(u, 1280, 800)
	if u.signin.looped {
		t.Fatal("the background animated with Reduce motion on")
	}
	u.d.Settings.ReduceMotion = false
	frame(u, 1280, 800)
	if !u.signin.looped {
		t.Fatal("the background didn't animate")
	}
}

func TestSignIn_AmbientStopsAfterSignIn(t *testing.T) {
	u := signInScreen(t)
	u.d.Settings.ReduceMotion = false
	frame(u, 1280, 800)
	u.SignIn("me@x", "pw", true)
	u.Drain()
	frame(u, 1280, 800)
	if u.Screen() != ScreenCameras || u.signin.looped {
		t.Fatalf("after signing in: screen %v, background still animating %v", u.Screen(), u.signin.looped)
	}
}

func TestSignIn_LargeFields(t *testing.T) {
	u := signInScreen(t)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Constraints: layout.Constraints{Max: image.Pt(400, 200)}}
	if d := u.field(gtx, &u.signin.email, "Email", nil); d.Size.Y != 40 {
		t.Fatalf("field %d dp tall, want 40", d.Size.Y)
	}
}
