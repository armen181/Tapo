package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/armen181/Tapo/internal/account"
	"github.com/armen181/Tapo/internal/store"
)

// logf prints a timestamped line to stderr.
func (a *app) logf(format string, args ...any) {
	fmt.Fprintf(a.errOut, "[%s] %s\n", time.Now().Format("15:04:05"), fmt.Sprintf(format, args...))
}

// managerOptions applies TAPO_RELAY_CALLS, TAPO_RELAY_LF=1 and -v logging.
func (a *app) managerOptions(verbose bool) account.ManagerOptions {
	o := account.ManagerOptions{HTTP: a.cloud.HTTP, RelayLF: a.getenv("TAPO_RELAY_LF") == "1"}
	if v, err := strconv.Atoi(a.getenv("TAPO_RELAY_CALLS")); err == nil && v >= 1 {
		o.RelayCalls = v
	}
	if verbose {
		o.Logf = a.logf
	}
	return o
}

// signedIn restores the saved session. Without a usable keychain it signs
// in for this run only, from TAPO_USER/TAPO_PASS or prompts.
func (a *app) signedIn(ctx context.Context, verbose bool) (*account.Account, error) {
	acc := account.New(a.cloud, a.store, a.managerOptions(verbose))
	err := acc.Restore(ctx)
	if errors.Is(err, store.ErrKeychain) {
		fmt.Fprintf(a.errOut, "warning: %v; signing in for this run only\n", err)
		var user, pass string
		if user, pass, err = a.credentials(""); err == nil {
			err = acc.SignIn(ctx, user, pass, false)
		}
	}
	if err != nil {
		return nil, err
	}
	return acc, nil
}
