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
	cmds  []*exec.Cmd
	out   string // what the fake command prints
	block bool   // the fake command waits (an unclicked notification)
}

func (r *recorder) run(name string, args ...string) *exec.Cmd {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, append([]string{name}, args...))
	var c *exec.Cmd
	switch {
	case r.block:
		c = exec.Command("sleep", "2")
	case r.out != "":
		c = exec.Command("echo", r.out)
	default:
		c = exec.Command("true")
	}
	r.cmds = append(r.cmds, c)
	return c
}

func envOf(c *exec.Cmd, key string) (string, bool) {
	for _, kv := range c.Env {
		if v, ok := strings.CutPrefix(kv, key+"="); ok {
			return v, true
		}
	}
	return "", false
}

func found(name string) (string, error) { return "/usr/bin/" + name, nil }
func missing(string) (string, error)    { return "", exec.ErrNotFound }

const evil = `Bob's "cam" $(rm -rf ~)`

func TestNotify_Linux(t *testing.T) {
	r := &recorder{}
	n := New("linux", r.run, found)
	if err := n.Show("Motion at Padest", "21:36", func() {}); err != nil {
		t.Fatal(err)
	}
	if err := n.Show("Motion at Padest", "21:36", nil); err != nil { // no click handler: nothing to wait for
		t.Fatal(err)
	}
	want := [][]string{
		{"/usr/bin/notify-send", "-a", "Tapo Viewer", "--action=default=Open", "--wait", "--", "Motion at Padest", "21:36"},
		{"/usr/bin/notify-send", "-a", "Tapo Viewer", "--", "Motion at Padest", "21:36"},
	}
	if len(r.calls) != 2 || !slices.Equal(r.calls[0], want[0]) || !slices.Equal(r.calls[1], want[1]) {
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
	if !strings.Contains(script, "CreateTextNode($env:TAPO_NOTIFY_TITLE)") || !strings.Contains(script, "CreateTextNode($env:TAPO_NOTIFY_BODY)") || !strings.Contains(script, "ToastNotificationManager") {
		t.Fatalf("script %s", script)
	}
	if v, _ := envOf(r.cmds[0], "TAPO_NOTIFY_TITLE"); v != "Motion at Padest" {
		t.Fatalf("title passed as %q", v)
	}
}

func TestNotify_Mac(t *testing.T) {
	r := &recorder{}
	n := New("darwin", r.run, found)
	if err := n.Show("Motion at Padest", "21:36", nil); err != nil {
		t.Fatal(err)
	}
	want := []string{"/usr/bin/osascript", "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", "Motion at Padest", "21:36"}
	if !slices.Equal(r.calls[0], want) {
		t.Fatalf("argv %q", r.calls[0])
	}
}

func TestNotify_Escaping(t *testing.T) {
	for _, name := range []string{evil, "x’+(Start-Process calc)+’", "Mom‘s ‚room‛"} {
		r := &recorder{}
		if err := New("linux", r.run, found).Show(name, "x", nil); err != nil {
			t.Fatal(err)
		}
		if got := r.calls[0][len(r.calls[0])-2]; got != name { // its own argument; no shell sees it
			t.Fatalf("linux title %q", got)
		}
		r = &recorder{}
		_ = New("windows", r.run, found).Show(name, "line1\nline2", nil)
		script := r.calls[0][len(r.calls[0])-1]
		if strings.Contains(script, name) || strings.Contains(script, "calc") || strings.Contains(script, "Mom") {
			t.Fatalf("a camera name reached the PowerShell script: %s", script)
		}
		if v, _ := envOf(r.cmds[0], "TAPO_NOTIFY_TITLE"); v != name {
			t.Fatalf("windows title %q, want %q", v, name)
		}
		r = &recorder{}
		_ = New("darwin", r.run, found).Show(name, `back\slash`, nil)
		if got := r.calls[0][len(r.calls[0])-2]; got != name {
			t.Fatalf("mac title %q: passed as an argument, never inside the script", got)
		}
	}
}

func TestNotify_LinuxBodyMarkup(t *testing.T) {
	r := &recorder{}
	_ = New("linux", r.run, found).Show("Motion at A&B", "cam <1> & co", nil)
	if got := r.calls[0][len(r.calls[0])-1]; got != "cam &lt;1&gt; &amp; co" {
		t.Fatalf("body %q: notify-send reads the body as markup", got)
	}
}

func TestNotify_WaitingCapped(t *testing.T) {
	r := &recorder{block: true}
	n := New("linux", r.run, found)
	for i := 0; i < 5; i++ {
		_ = n.Show("Motion", "x", func() {})
	}
	waiting := 0
	for _, c := range r.calls {
		if slices.Contains(c, "--wait") {
			waiting++
		}
	}
	if waiting > maxWaiting {
		t.Fatalf("%d notify-send processes kept waiting, want at most %d", waiting, maxWaiting)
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
