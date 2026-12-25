package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"golang.org/x/term"

	"tapo-go/internal/store"
	"tapo-go/internal/tapo"
)

// app holds what every command needs.
type app struct {
	cloud  *tapo.Client
	store  *store.Store
	in     io.Reader
	lines  *bufio.Reader
	out    io.Writer
	errOut io.Writer
	getenv func(string) string
}

// newApp builds the real app; tests replace it.
var newApp = func(in io.Reader, out, errOut io.Writer) *app {
	return &app{
		cloud:  tapo.NewClient(),
		store:  store.New(),
		in:     in,
		lines:  bufio.NewReader(in),
		out:    out,
		errOut: errOut,
		getenv: os.Getenv,
	}
}

// signalContext is cancelled by Ctrl+C (and SIGTERM where it exists).
func signalContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// session restores the saved session (renewing it if needed) and lists the
// account's devices. Without a usable keychain it signs in for this run
// only, from TAPO_USER/TAPO_PASS or prompts.
func (a *app) session(ctx context.Context) (*store.Keeper, []tapo.Device, error) {
	sess, err := store.Restore(ctx, a.cloud, a.store)
	pass := ""
	if errors.Is(err, store.ErrKeychain) {
		fmt.Fprintf(a.errOut, "warning: %v; signing in for this run only\n", err)
		var user string
		if user, pass, err = a.credentials(""); err == nil {
			sess, err = a.cloud.Login(ctx, user, pass, tapo.NewNonce())
		}
	}
	if err != nil {
		return nil, nil, err
	}
	devices, err := a.cloud.Devices(ctx, sess)
	if err != nil {
		return nil, nil, err
	}
	return store.NewKeeper(a.cloud, a.store, sess, pass), devices, nil
}

// readLine prints prompt and reads one line from stdin.
func (a *app) readLine(prompt string) (string, error) {
	if prompt != "" {
		io.WriteString(a.out, prompt)
	}
	line, err := a.lines.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// readPassword reads without echo from a terminal, else a plain line.
func (a *app) readPassword() (string, error) {
	if f, ok := a.in.(*os.File); ok && term.IsTerminal(int(f.Fd())) {
		io.WriteString(a.out, "Password: ")
		b, err := term.ReadPassword(int(f.Fd()))
		io.WriteString(a.out, "\n")
		return string(b), err
	}
	return a.readLine("")
}

func cameras(devices []tapo.Device) []tapo.Device {
	var out []tapo.Device
	for _, d := range devices {
		if d.IsCamera() {
			out = append(out, d)
		}
	}
	return out
}
