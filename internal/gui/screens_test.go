package gui

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/armen181/Tapo/internal/account"
)

// shoot renders the UI off-screen and writes testdata/screens/<name>.png,
// for a person to look at. Runs only with TAPO_SCREENSHOTS=1.
func shoot(t *testing.T, u *UI, w, h int, name string) {
	t.Helper()
	if os.Getenv("TAPO_SCREENSHOTS") != "1" {
		t.Skip("set TAPO_SCREENSHOTS=1 to render screenshots")
	}
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	var r input.Router // a real source: widgets draw enabled, as in the app
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)), Now: time.Now(), Source: r.Source()}
	u.Layout(gtx)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("testdata", "screens", name+".png")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// shootRouted is shoot with the router's source, so focus shows as in the app.
func shootRouted(t *testing.T, u *UI, x *routed, w, h int, name string) {
	t.Helper()
	if os.Getenv("TAPO_SCREENSHOTS") != "1" {
		t.Skip("set TAPO_SCREENSHOTS=1 to render screenshots")
	}
	win, err := headless.NewWindow(w, h)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	var ops op.Ops
	gtx := layout.Context{Ops: &ops, Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)), Now: time.Now(), Source: x.r.Source()}
	u.Layout(gtx)
	x.r.Frame(&ops)
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join("testdata", "screens", name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

func signInUI(t *testing.T) *UI {
	u, _ := newTestUI(t, newFakeAccount(4))
	u.Start()
	u.Drain()
	return u
}

func TestScreens_SignIn(t *testing.T) {
	for _, s := range []struct{ w, h int }{{400, 700}, {800, 600}, {1280, 800}} {
		shoot(t, signInUI(t), s.w, s.h, fmt.Sprintf("signin-%d", s.w))
	}
	u := signInUI(t)
	u.signin.email.SetText("me@example.com")
	u.signin.password.SetText("secret")
	u.SignIn("me@example.com", "bad", true)
	u.Drain()
	shoot(t, u, 800, 600, "signin-error")
	busy := signInUI(t)
	busy.signin.email.SetText("me@example.com")
	busy.signin.busy = true
	shoot(t, busy, 800, 600, "signin-busy")
}

func TestScreens_Offline(t *testing.T) {
	a := newFakeAccount(2)
	a.restoreErrs = []error{fmt.Errorf("%w: dial tcp: no route to host", account.ErrOffline)}
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	shoot(t, u, 800, 600, "offline-800")
}
