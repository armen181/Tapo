//go:build !linux && !freebsd && !openbsd && !netbsd && !darwin && !windows

package appearance

import (
	"context"
	"os/exec"
)

func hide(*exec.Cmd) {}

func detect(context.Context) Info { return Info{} }
