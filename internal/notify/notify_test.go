package notify

import (
	"errors"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu    sync.Mutex
	calls [][]string
	out   string // what the fake command prints
}

func (r *recorder) run(name string, args ...string) *exec.Cmd {
	r.mu.Lock()
	r.calls = append(r.calls, append([]string{name}, args...))
	out := r.out
	r.mu.Unlock()
	if out != "" {
		return exec.Command("echo", out)
	}
	return exec.Command("true")
}

func found(name string) (string, error) { return "/usr/bin/" + name, nil }
func missing(string) (string, error)    { return "", exec.ErrNotFound }

const evil = `Bob's "cam" $(rm -rf ~)`

func TestNotify_Linux(t *testing.T) {
	r := &recorder{}
	n := New("linux", r.run, found)
	if err := n.Show("Motion at Padest", "21:36", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/notify-send", "-a", "Tapo Viewer", "--action=default=Open", "--wait", "--", "Motion at Padest", "21:36"}
	if len(r.calls) != 1 || !slices.Equal(r.calls[0], want) {
		t.Fatalf("argv %q\nwant %q", r.calls, want)
	}
}

func TestNotify_LinuxClick(t *testing.T) {
	r := &recorder{out: "default"}
	n := New("linux", r.run, found)
	clicked := make(chan struct{})
	if err := n.Show("Motion at Padest", "21:36", func() { close(clicked) }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-clicked:
	case <-time.After(2 * time.Second):
		t.Fatal("clicking the notification didn't call back")
	}
}

func TestNotify_Windows(t *testing.T) {
	r := &recorder{}
	n := New("windows", r.run, found)
	if err := n.Show("Motion at Padest", "21:36", nil); err != nil {
		t.Fatal(err)
	}
	c := r.calls[0]
	if c[0] != "/usr/bin/powershell.exe" || !slices.Contains(c, "-NoProfile") || c[len(c)-2] != "-Command" {
		t.Fatalf("argv %q", c)
	}
	script := c[len(c)-1]
	if !strings.Contains(script, "CreateTextNode('Motion at Padest')") || !strings.Contains(script, "CreateTextNode('21:36')") || !strings.Contains(script, "ToastNotificationManager") {
		t.Fatalf("script %s", script)
	}
}

func TestNotify_Mac(t *testing.T) {
	r := &recorder{}
	n := New("darwin", r.run, found)
	if err := n.Show("Motion at Padest", "21:36", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/osascript", "-e", `display notification "21:36" with title "Motion at Padest"`}
	if !slices.Equal(r.calls[0], want) {
		t.Fatalf("argv %q", r.calls[0])
	}
}

func TestNotify_Escaping(t *testing.T) {
	r := &recorder{}
	if err := New("linux", r.run, found).Show(evil, "x", nil); err != nil {
		t.Fatal(err)
	}
	if got := r.calls[0][6]; got != evil { // its own argument; no shell sees it
		t.Fatalf("linux title %q", got)
	}
	r = &recorder{}
	_ = New("windows", r.run, found).Show(evil, "line1\nline2", nil)
	script := r.calls[0][len(r.calls[0])-1]
	if !strings.Contains(script, `CreateTextNode('Bob''s "cam" $(rm -rf ~)')`) || !strings.Contains(script, "CreateTextNode('line1 line2')") {
		t.Fatalf("windows script %s", script)
	}
	r = &recorder{}
	_ = New("darwin", r.run, found).Show(evil, `back\slash`, nil)
	if got := r.calls[0][2]; got != `display notification "back\\slash" with title "Bob's \"cam\" $(rm -rf ~)"` {
		t.Fatalf("mac script %s", got)
	}
}

func TestNotify_Unsupported(t *testing.T) {
	r := &recorder{}
	if n := New("linux", r.run, missing); n.Available() || !errors.Is(n.Show("a", "b", nil), ErrUnsupported) {
		t.Fatal("no notify-send: want ErrUnsupported")
	}
	if n := New("plan9", r.run, found); n.Available() {
		t.Fatal("unknown system reported available")
	}
	if len(r.calls) != 0 {
		t.Fatalf("ran %q", r.calls)
	}
}
