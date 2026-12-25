// Package notify shows desktop notifications with each system's own tool
// (notify-send, a PowerShell toast, osascript). No shell is ever used, and
// no text is ever put inside a script: texts go to the tool as their own
// arguments (notify-send, osascript's argv) or environment variables
// (PowerShell), so a camera name can't change what runs.
package notify

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
)

// maxWaiting caps notify-send processes kept waiting for a click: GNOME
// keeps clickable notifications until they're dismissed, so each would
// otherwise hold a process for days. Past the cap, notifications still
// show, just without the click action.
const maxWaiting = 3

// ErrUnsupported means the system has no notification tool we can use.
var ErrUnsupported = errors.New("notify: no notification tool on this system")

// Notifier shows notifications.
type Notifier struct {
	goos     string
	run      func(name string, args ...string) *exec.Cmd
	lookPath func(string) (string, error)

	mu      sync.Mutex
	waiting int
}

// New returns a notifier for goos that starts tools with run.
func New(goos string, run func(name string, args ...string) *exec.Cmd, lookPath func(string) (string, error)) *Notifier {
	return &Notifier{goos: goos, run: run, lookPath: lookPath}
}

// Default is the notifier for this computer.
func Default() *Notifier { return New(runtime.GOOS, exec.Command, exec.LookPath) }

func (n *Notifier) tool() (string, error) {
	name := map[string]string{"linux": "notify-send", "freebsd": "notify-send", "windows": "powershell.exe", "darwin": "osascript"}[n.goos]
	if name == "" {
		return "", ErrUnsupported
	}
	p, err := n.lookPath(name)
	if err != nil {
		return "", ErrUnsupported
	}
	return p, nil
}

// Available reports whether notifications can be shown.
func (n *Notifier) Available() bool {
	_, err := n.tool()
	return err == nil
}

// Show displays a notification. onClick (may be nil) runs if the user
// clicks it, where the system reports clicks (Linux).
func (n *Notifier) Show(title, body string, onClick func()) error {
	tool, err := n.tool()
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	wait := false
	switch n.goos {
	case "windows":
		cmd = n.run(tool, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", toastScript)
		cmd.Env = append(os.Environ(), "TAPO_NOTIFY_TITLE="+oneLine(title), "TAPO_NOTIFY_BODY="+oneLine(body))
		hide(cmd)
	case "darwin":
		cmd = n.run(tool, "-e", "on run argv", "-e", "display notification (item 2 of argv) with title (item 1 of argv)", "-e", "end run", oneLine(title), oneLine(body))
	default:
		if onClick != nil {
			n.mu.Lock()
			if n.waiting < maxWaiting {
				n.waiting++
				wait = true
			}
			n.mu.Unlock()
		}
		args := []string{"-a", "Tapo Viewer"}
		if wait {
			args = append(args, "--action=default=Open", "--wait")
		}
		cmd = n.run(tool, append(args, "--", title, markup(body))...)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		n.done(wait)
		return err
	}
	go func() {
		_ = cmd.Wait()
		n.done(wait)
		if onClick != nil && strings.TrimSpace(out.String()) == "default" {
			onClick()
		}
	}()
	return nil
}

func (n *Notifier) done(wait bool) {
	if wait {
		n.mu.Lock()
		n.waiting--
		n.mu.Unlock()
	}
}

// markup escapes a notify-send body: many notification daemons read it
// as markup, so "A & B" or "<1>" would break it.
var markup = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// oneLine keeps a text on one line (toasts and macOS notifications).
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// toastScript shows a Windows toast. It never contains the texts: it reads
// them from the environment and adds them as XML text nodes, so a camera
// name can change neither the script nor the toast's XML.
var toastScript = strings.Join([]string{
	"[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null",
	"[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null",
	"$t = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)",
	"$x = $t.GetElementsByTagName('text')",
	"$x.Item(0).AppendChild($t.CreateTextNode($env:TAPO_NOTIFY_TITLE)) | Out-Null",
	"$x.Item(1).AppendChild($t.CreateTextNode($env:TAPO_NOTIFY_BODY)) | Out-Null",
	"$n = [Windows.UI.Notifications.ToastNotification]::new($t)",
	"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe').Show($n)",
}, "; ")
