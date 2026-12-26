//go:build linux || freebsd || openbsd || netbsd || dragonfly

package appearance

import (
	"context"
	"os/exec"
)

func hide(*exec.Cmd) {}

// detect reads the XDG desktop portal (GNOME, KDE and most desktops),
// through busctl or else gdbus.
func detect(ctx context.Context) Info {
	var info Info
	info.Scheme = parsePortalScheme(portal(ctx, "color-scheme"))
	info.Accent, info.HasAccent = parsePortalAccent(portal(ctx, "accent-color"))
	return info
}

func portal(ctx context.Context, key string) string {
	if ctx.Err() != nil {
		return ""
	}
	out, err := runCmd(ctx, "busctl", "--user", "call", "org.freedesktop.portal.Desktop",
		"/org/freedesktop/portal/desktop", "org.freedesktop.portal.Settings", "ReadOne", "ss",
		"org.freedesktop.appearance", key)
	if err == nil {
		return out
	}
	if ctx.Err() != nil {
		return ""
	}
	out, err = runCmd(ctx, "gdbus", "call", "--session", "--dest", "org.freedesktop.portal.Desktop",
		"--object-path", "/org/freedesktop/portal/desktop",
		"--method", "org.freedesktop.portal.Settings.ReadOne", "org.freedesktop.appearance", key)
	if err != nil {
		return ""
	}
	return out
}
