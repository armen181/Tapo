package appearance

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
)

func hide(*exec.Cmd) {}

func detect(ctx context.Context) Info {
	var info Info
	out, err := runCmd(ctx, "defaults", "read", "-g", "AppleInterfaceStyle")
	if ctx.Err() != nil {
		return Info{}
	}
	info.Scheme = parseMacStyle(out, err)
	out, err = runCmd(ctx, "defaults", "read", "-g", "AppleAccentColor")
	n, convErr := strconv.Atoi(strings.TrimSpace(out))
	info.Accent, info.HasAccent = macAccent(n, err == nil && convErr == nil)
	return info
}
