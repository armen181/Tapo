package appearance

import (
	"context"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows/registry"
)

func hide(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

// detect reads the registry directly (no helper process, no console window).
func detect(context.Context) Info {
	var info Info
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("AppsUseLightTheme"); err == nil {
			info.Scheme = windowsScheme(uint32(v))
		}
		k.Close()
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE); err == nil {
		if v, _, err := k.GetIntegerValue("AccentColor"); err == nil {
			info.Accent, info.HasAccent = windowsAccent(uint32(v)), true
		}
		k.Close()
	}
	return info
}
