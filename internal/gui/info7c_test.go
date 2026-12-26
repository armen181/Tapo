package gui

import (
	"testing"

	"gioui.org/f32"
)

func infoTab(t *testing.T) (*UI, *routed) {
	t.Helper()
	u, a, _ := playing(t, 0)
	a.mu.Lock()
	a.cams[0].MAC, a.cams[0].IP = "AA-BB-CC-DD-EE-FF", "192.168.1.20"
	a.mu.Unlock()
	u.recordTexts = true
	x := &routed{}
	x.frame(u, 1920, 1000) // the inspector opens beside the video
	u.setPanelTab(tabInfo)
	x.frame(u, 1920, 1000)
	x.frame(u, 1920, 1000)
	return u, x
}

func TestInfo_Grouped(t *testing.T) {
	u, _ := infoTab(t)
	p := newPix(t, 1920, 1000)
	x := &routed{}
	p.frame(t, u, x)
	img := p.frame(t, u, x)
	b, ok := boundsOf(x, "Copy MAC")
	if !ok {
		t.Fatal("no MAC row")
	}
	if c := img.RGBAAt(b.Min.X+3, b.Min.Y+b.Dy()/2); !nearColour(c, panelGroupFill(), 3) {
		t.Fatalf("MAC row background %v, want the inset group's %v", c, panelGroupFill())
	}
}

func TestInfo_ClickCopies(t *testing.T) {
	u, x := infoTab(t)
	b, ok := boundsOf(x, "Copy MAC")
	if !ok {
		t.Fatal("no MAC row")
	}
	x.click(f32.Pt(float32(b.Min.X+b.Dx()/2), float32(b.Min.Y+b.Dy()/2)))
	x.frame(u, 1920, 1000)
	x.frame(u, 1920, 1000)
	_, data, ok := x.r.WriteClipboard()
	if !ok || string(data) != "AA-BB-CC-DD-EE-FF" {
		t.Fatalf("clipboard %q (%v), want the MAC", data, ok)
	}
	if u.toast != "Copied" {
		t.Fatalf("toast %q, want Copied", u.toast)
	}
}

func TestPTZ_SavePositionPlus(t *testing.T) {
	if savePositionIcon != icAdd {
		t.Fatal("Save position doesn't use the plus icon")
	}
}

func TestSignin_ErrorNoJump(t *testing.T) {
	a := newFakeAccount(4)
	u, _ := newTestUI(t, a)
	u.Start()
	u.Drain()
	var x routed
	x.frame(u, 1280, 800)
	before, ok := boundsOf(&x, "Sign in")
	if !ok {
		t.Fatal("no Sign in button")
	}
	u.SignIn("me@x", "bad", true)
	u.Drain()
	x.frame(u, 1280, 800)
	x.frame(u, 1280, 800)
	if u.signin.err == "" {
		t.Fatal("no error")
	}
	after, _ := boundsOf(&x, "Sign in")
	if after != before {
		t.Fatalf("Sign in moved from %v to %v when the error appeared", before, after)
	}
}
