// Package notify shows desktop notifications with each system's own tool
// (notify-send, a PowerShell toast, osascript). No shell is ever used:
// every text goes to the tool as one argument or a safely quoted string.
package notify

import (
	"bytes"
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

// ErrUnsupported means the system has no notification tool we can use.
var ErrUnsupported = errors.New("notify: no notification tool on this system")

// Notifier shows notifications.
type Notifier struct {
	goos     string
	run      func(name string, args ...string) *exec.Cmd
	lookPath func(string) (string, error)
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
	switch n.goos {
	case "windows":
		cmd = n.run(tool, "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", toastScript(title, body))
		hide(cmd)
	case "darwin":
		cmd = n.run(tool, "-e", "display notification "+appleString(body)+" with title "+appleString(title))
	default:
		cmd = n.run(tool, "-a", "Tapo Viewer", "--action=default=Open", "--wait", "--", title, body)
	}
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		_ = cmd.Wait()
		if onClick != nil && strings.TrimSpace(out.String()) == "default" {
			onClick()
		}
	}()
	return nil
}

// oneLine keeps a text on one line (toasts and AppleScript strings).
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// psString is a PowerShell single-quoted literal: nothing in it expands.
func psString(s string) string { return "'" + strings.ReplaceAll(oneLine(s), "'", "''") + "'" }

// appleString is an AppleScript string literal.
func appleString(s string) string {
	s = strings.ReplaceAll(oneLine(s), `\`, `\\`)
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

// toastScript shows a Windows toast; texts are added as text nodes, so
// they can't change the toast's XML.
func toastScript(title, body string) string {
	return strings.Join([]string{
		"[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] | Out-Null",
		"[Windows.Data.Xml.Dom.XmlDocument, Windows.Data.Xml.Dom.XmlDocument, ContentType = WindowsRuntime] | Out-Null",
		"$t = [Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)",
		"$x = $t.GetElementsByTagName('text')",
		"$x.Item(0).AppendChild($t.CreateTextNode(" + psString(title) + ")) | Out-Null",
		"$x.Item(1).AppendChild($t.CreateTextNode(" + psString(body) + ")) | Out-Null",
		"$n = [Windows.UI.Notifications.ToastNotification]::new($t)",
		"[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\\WindowsPowerShell\\v1.0\\powershell.exe').Show($n)",
	}, "; ")
}
