package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/armen181/Tapo/internal/store"
)

func (a *app) login(args []string) error {
	fs := a.flags("login")
	email := fs.String("email", "", "Tapo account email (or set TAPO_USER)")
	remember := fs.Bool("remember", true, "keep the password in the system keychain to renew expired sessions")
	if err := parse(fs, args); err != nil {
		return err
	}
	user, pass, err := a.credentials(*email)
	if err != nil {
		return err
	}

	ctx, cancel := signalContext()
	defer cancel()
	sess, err := store.SignIn(ctx, a.cloud, a.store, user, pass, *remember)
	if sess == nil {
		return err
	}
	if devices, derr := a.cloud.Devices(ctx, sess); derr == nil {
		fmt.Fprintf(a.out, "Signed in as %s (%d cameras)\n", user, len(cameras(devices)))
	} else {
		fmt.Fprintf(a.out, "Signed in as %s (could not list cameras: %v)\n", user, derr)
	}
	if errors.Is(err, store.ErrNotSaved) {
		fmt.Fprintf(a.errOut, "warning: %v; you will need to sign in again next time\n", err)
	}
	return nil
}

// credentials returns the email (flag, TAPO_USER or prompt) and password
// (TAPO_PASS or prompt without echo).
func (a *app) credentials(email string) (user, pass string, err error) {
	user = strings.TrimSpace(email)
	if user == "" {
		user = strings.TrimSpace(a.getenv("TAPO_USER"))
	}
	if user == "" {
		if user, err = a.readLine("Email: "); err != nil {
			return "", "", fmt.Errorf("reading email: %w", err)
		}
		user = strings.TrimSpace(user)
	}
	if user == "" {
		return "", "", errors.New("no email given")
	}
	pass = a.getenv("TAPO_PASS")
	if pass == "" {
		if pass, err = a.readPassword(); err != nil {
			return "", "", fmt.Errorf("reading password: %w", err)
		}
	}
	return user, pass, nil
}

func (a *app) logout(args []string) error {
	if err := parse(a.flags("logout"), args); err != nil {
		return err
	}
	if err := a.store.Clear(); err != nil {
		return err
	}
	fmt.Fprintln(a.out, "Signed out")
	return nil
}
