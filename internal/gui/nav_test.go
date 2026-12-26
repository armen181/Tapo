package gui

import (
	"errors"
	"fmt"
	"image"
	"strings"
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/store"
	"github.com/armen181/Tapo/internal/video"
)

func newTestUI(t *testing.T, a *fakeAccount) (*UI, *fakeFeeds) {
	t.Helper()
	feeds := newFakeFeeds()
	u := NewUI(Deps{
		Account:     a,
		Feeds:       feeds,
		Settings:    LoadSettings(t.TempDir() + "/settings.json"),
		SnapshotDir: t.TempDir(),
		Now:         time.Now,
	})
	// Layout is final in one frame; motion tests turn this off and drive
	// the clock (spec "Stage 7b: Testing").
	u.d.Settings.ReduceMotion = true
	// Background work (settings saves) must finish before the temporary
	// folders are removed (cleanups run last-registered first).
	t.Cleanup(u.Drain)
	return u, feeds
}

// frame lays the UI out once without a GPU (ops are only recorded).
func frame(u *UI, w, h int) {
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)),
		Now:         time.Now(),
	}
	u.Layout(gtx)
}

func TestNav_RestoreSignedIn(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	u, _ := newTestUI(t, a)
	u.Start()
	if u.Screen() != ScreenStarting {
		t.Fatalf("screen before restore finished = %v", u.Screen())
	}
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen = %v", u.Screen())
	}
}

func TestNav_RestoreSignedOut(t *testing.T) {
	for _, err := range []error{store.ErrSignedOut, store.ErrKeychain} {
		a := newFakeAccount(4)
		a.restoreErr = err
		u, _ := newTestUI(t, a)
		u.Start()
		u.Drain()
		if u.Screen() != ScreenSignIn {
			t.Fatalf("restore error %v → screen %v", err, u.Screen())
		}
	}
}

func TestNav_NoFFmpeg(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	u := NewUI(Deps{Account: a, Feeds: newFakeFeeds(), Settings: LoadSettings(t.TempDir() + "/s.json"),
		FFmpegErr: video.ErrNoFFmpeg, Now: time.Now})
	u.Start()
	u.Drain()
	if u.Screen() != ScreenNoFFmpeg {
		t.Fatalf("screen = %v", u.Screen())
	}
}

func TestNav_SignInFlow(t *testing.T) {
	a := newFakeAccount(4)
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.SignIn("me@x", "bad", true)
	u.Drain()
	if u.Screen() != ScreenSignIn || !strings.Contains(u.signin.err, "Incorrect email or password") {
		t.Fatalf("screen %v, error %q", u.Screen(), u.signin.err)
	}
	u.SignIn("me@x", "pw", true)
	u.Drain()
	if u.Screen() != ScreenCameras || u.signin.err != "" {
		t.Fatalf("screen %v, error %q", u.Screen(), u.signin.err)
	}
	if last := a.calls[len(a.calls)-1]; last != "signin me@x remember" {
		t.Fatalf("last call %q", last)
	}
}

func TestNav_SignInDoesNotBlock(t *testing.T) {
	a := newFakeAccount(4)
	a.signInDelay = 2 * time.Second
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	start := time.Now()
	u.SignIn("me@x", "pw", true)
	frame(u, 800, 600)
	if d := time.Since(start); d > 300*time.Millisecond {
		t.Fatalf("SignIn + a frame took %v: the UI waited on the account", d)
	}
	if !u.signin.busy {
		t.Fatal("the sign-in form isn't marked busy while signing in")
	}
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("screen = %v", u.Screen())
	}
}

func TestNav_SignOut(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.SignOut()
	u.Drain()
	if u.Screen() != ScreenSignIn || a.calls[len(a.calls)-1] != "signout" {
		t.Fatalf("screen %v calls %v", u.Screen(), a.calls)
	}
}

func TestFriendly(t *testing.T) {
	if got := friendly(errOffline); got != "The camera is offline" {
		t.Fatalf("offline → %q", got)
	}
	wrapped := fmt.Errorf("gave up after 1 attempts: %w", errOffline)
	if got := friendly(wrapped); got != "The camera is offline" {
		t.Fatalf("wrapped offline → %q", got)
	}
}

func TestNav_RestoreOfflineRetries(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErrs = []error{fmt.Errorf("%w: dial tcp: no route to host", account.ErrOffline)}
	a.restoreErr = nil
	u, _ := newTestUI(t, a)
	c := &clock{t: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)}
	u.d.Now = c.now
	u.Start()
	u.Drain()
	if u.Screen() != ScreenOffline {
		t.Fatalf("screen = %v, want offline (not the sign-in form)", u.Screen())
	}
	c.advance(time.Minute)
	frame(u, 800, 600) // the retry is due
	u.Drain()
	if u.Screen() != ScreenCameras {
		t.Fatalf("after the automatic retry: screen %v", u.Screen())
	}
}

func TestNav_SignInNotRememberedNoNotice(t *testing.T) {
	a := newFakeAccount(4)
	a.saved = false // nothing in the keychain, as requested
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.SignIn("me@x", "pw", false)
	u.Drain()
	if u.Screen() != ScreenCameras || u.notice != "" {
		t.Fatalf("screen %v notice %q", u.Screen(), u.notice)
	}
}

func TestNav_SignOutClearsPictures(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	u, feeds := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.SignOut()
	u.Drain()
	feeds.mu.Lock()
	n := feeds.cleared
	feeds.mu.Unlock()
	if n != 1 {
		t.Fatalf("pictures cleared %d times on sign-out, want 1", n)
	}
}

func TestNav_SignOutError(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	a.signOutErr = errors.New("keychain locked")
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.SignOut()
	u.Drain()
	if !strings.Contains(u.toast, "keychain locked") {
		t.Fatalf("toast %q: a failed sign-out must be reported", u.toast)
	}
}

func TestNav_SignInRightAfterSignOut(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	a.signOutDelay = 150 * time.Millisecond
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.SignOut()
	u.SignIn("me@x", "pw", true) // before the sign-out finished
	u.Drain()
	if !a.Status().SignedIn || u.Screen() != ScreenCameras {
		t.Fatalf("signed in %v screen %v: the earlier sign-out undid the new sign-in", a.Status().SignedIn, u.Screen())
	}
}

func TestSignIn_FocusEachShow(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = nil
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	u.signin.focused = true // the form was shown and focused before
	u.SignOut()
	if u.signin.focused {
		t.Fatal("showing the sign-in screen again doesn't focus the form")
	}
	if got := u.signin.email.Text(); got != "me@x" {
		t.Fatalf("email field %q, want the account that just signed out", got)
	}
	frame(u, 800, 600)
	if !u.signin.focused {
		t.Fatal("not focused after a frame")
	}
}

func TestNav_RestoreExpiredPrefillsEmail(t *testing.T) {
	a := newFakeAccount(4)
	a.restoreErr = store.ErrSignedOut // the saved session expired
	a.lastEmail = "me@x"
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	if u.Screen() != ScreenSignIn || u.signin.email.Text() != "me@x" {
		t.Fatalf("screen %v email %q: the form should know who was signed in", u.Screen(), u.signin.email.Text())
	}
}
