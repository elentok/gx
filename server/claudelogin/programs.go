package claudelogin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/elentok/gx/harness"
)

// The exit codes of `security show-keychain-info`.
const (
	keychainUnlocked = 0
	keychainLocked   = 36
	// keychainLockedHeadless is what a session with no UI gets for a locked one.
	keychainLockedHeadless = 152
)

// outputDelay bounds the wait for a child that outlives its program and holds
// the output pipe.
const outputDelay = time.Second

// keychain is what one keychain check learned; the zero value learned nothing.
type keychain int

const (
	keychainUnknown keychain = iota
	keychainOpen
	keychainShut
)

// authStatus is the part of `claude auth status --json` gx reads.
type authStatus struct {
	LoggedIn         bool       `json:"loggedIn"`
	AuthMethod       string     `json:"authMethod"`
	LoginExpiresAt   *time.Time `json:"loginExpiresAt"`
	Email            string     `json:"email"`
	SubscriptionType string     `json:"subscriptionType"`
}

// run runs one program under the program timeout, with the agents' env.
func (l *Login) run(ctx context.Context, path string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, l.opts.ProgramTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = l.env
	cmd.WaitDelay = outputDelay
	return cmd.Output()
}

// readKeychain runs the keychain check. Off macOS there is none, and no error.
func (l *Login) readKeychain(ctx context.Context) (keychain, error) {
	if l.opts.GOOS != "darwin" {
		return keychainUnknown, nil
	}
	home := harness.LookupEnv(l.env, "HOME")
	if home == "" {
		return keychainUnknown, errors.New("keychain check: HOME is not set")
	}
	path, err := l.lookPath("security")
	if err != nil {
		return keychainUnknown, fmt.Errorf("keychain check: %w", err)
	}
	_, err = l.run(ctx, path, "show-keychain-info", filepath.Join(home, "Library", "Keychains", "login.keychain-db"))
	code := keychainUnlocked
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return keychainUnknown, fmt.Errorf("keychain check: %w", err)
		}
		code = exit.ExitCode()
	}
	switch code {
	case keychainUnlocked:
		return keychainOpen, nil
	case keychainLocked, keychainLockedHeadless:
		l.mu.Lock()
		l.locks++
		l.mu.Unlock()
		return keychainShut, nil
	}
	return keychainUnknown, fmt.Errorf("keychain check: %w", err)
}

// readStatus parses stdout whatever the exit code: `auth status` exits 1 when
// logged out and still prints its JSON.
func (l *Login) readStatus(ctx context.Context, claude string) (*authStatus, error) {
	out, runErr := l.run(ctx, claude, "auth", "status", "--json")
	var st authStatus
	if err := json.Unmarshal(out, &st); err != nil {
		return nil, fmt.Errorf("claude auth status: %w", errors.Join(err, runErr))
	}
	return &st, nil
}
