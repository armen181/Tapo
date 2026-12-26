// Package appearance reads the operating system's light/dark preference and
// accent colour, so the app can follow them (spec "Stage 7b: Appearance").
package appearance

import (
	"context"
	"image/color"
	"os/exec"
	"time"
)

// Scheme is the system's colour preference.
type Scheme int

const (
	Unknown Scheme = iota // no preference reported
	Dark
	Light
)

func (s Scheme) String() string { return [...]string{"unknown", "dark", "light"}[s] }

// Info is what the system reports.
type Info struct {
	Scheme    Scheme
	Accent    color.NRGBA
	HasAccent bool
}

// timeout bounds one Detect call: a missing or hung helper never delays
// the app (Detect runs off the UI goroutine anyway).
const timeout = 2 * time.Second

// Detect asks the system for its scheme and accent. It never fails: what
// can't be read is reported as Unknown / no accent.
func Detect(ctx context.Context) Info {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return detect(ctx)
}

// runCmd runs a helper program and returns its standard output (tests
// replace it).
var runCmd = func(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	hide(cmd)
	out, err := cmd.Output()
	return string(out), err
}
