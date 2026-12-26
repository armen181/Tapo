// Command tapo-go is a TP-Link Tapo camera client for Linux, Windows and
// macOS: sign in once, list cameras, and watch them in mpv/VLC.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
)

const usageText = `tapo-go — watch your TP-Link Tapo cameras

Usage:
  tapo-go <command> [options]

Commands:
  login     sign in to your Tapo account (saved in the system keychain)
  logout    forget the saved sign-in
  list      list your cameras
  play      watch a camera in mpv or VLC:      tapo-go play "Front Door"
  serve     serve camera streams over local HTTP for any player
  capture   record a camera's raw relay stream to a file (for debugging)
  version   print the version

Run "tapo-go <command> -h" for a command's options.
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// errUsage marks command-line mistakes (exit status 2).
var errUsage = errors.New("usage error")

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Fprint(stdout, usageText)
		return 0
	}
	if args[0] == "version" || args[0] == "--version" {
		fmt.Fprintln(stdout, "tapo-go", version())
		return 0
	}
	a := newApp(stdin, stdout, stderr)
	cmds := map[string]func([]string) error{
		"login":   a.login,
		"logout":  a.logout,
		"list":    a.list,
		"serve":   a.serve,
		"play":    a.play,
		"capture": a.capture,
	}
	cmd, ok := cmds[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "tapo-go: unknown command %q\n\n", args[0])
		fmt.Fprint(stderr, usageText)
		return 2
	}
	err := cmd(args[1:])
	switch {
	case err == nil, errors.Is(err, flag.ErrHelp):
		return 0
	case errors.Is(err, errUsage):
		return 2
	default:
		fmt.Fprintf(stderr, "tapo-go: %v\n", err)
		return 1
	}
}

// flags returns a flag set whose parse errors print to stderr.
func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet("tapo-go "+name, flag.ContinueOnError)
	fs.SetOutput(a.errOut)
	return fs
}

// parse parses flags, mapping mistakes to errUsage.
func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return errUsage
	}
	return nil
}

// buildVersion is the release's version, set when building a release:
// go build -ldflags "-X main.buildVersion=v0.1.0".
var buildVersion string

// version is the release's version, else the module's (go install
// …@v0.1.0), else "development build".
func version() string {
	if buildVersion != "" {
		return buildVersion
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "development build"
}
