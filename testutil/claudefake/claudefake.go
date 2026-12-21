// Package claudefake scripts what gx learns about the Claude login: the
// `claude auth status --json` of the fake claude (testutil/agentfake) and the
// keychain check of a fake macOS `security` (cmd/security). Both read a JSON
// state file that a test edits through Fake, and append to a call log.
package claudefake

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// DirEnv names the directory holding the state file, the lock and the call log.
// Unset, both programs act as an API key login that has no login features.
const DirEnv = "GX_CLAUDEFAKE_LOGIN_DIR"

const (
	stateFile = "state.json"
	callsFile = "calls.jsonl"
)

// CallsPath is the call log in the DirEnv directory dir.
func CallsPath(dir string) string { return filepath.Join(dir, callsFile) }

// State is everything the two programs answer from.
type State struct {
	LoggedIn   bool   `json:"loggedIn"`
	AuthMethod string `json:"authMethod"`
	// LoginExpiresAt is the end of the login, nil when the status names none.
	LoginExpiresAt   *time.Time `json:"loginExpiresAt"`
	Email            string     `json:"email"`
	SubscriptionType string     `json:"subscriptionType"`
	// KeychainExit is what `security show-keychain-info` exits with.
	KeychainExit int `json:"keychainExit"`
	// StatusFails makes `auth status` print text that is not JSON.
	StatusFails bool `json:"statusFails"`
	// StatusHang holds `auth status` until the state clears it.
	StatusHang bool `json:"statusHang,omitempty"`
	// API is how the test request and the interactive turns end; empty means APIOK.
	API string `json:"api"`
	// AgentFail lists the tickets whose agents' turns fail; see SetAgentFail.
	AgentFail []string `json:"agentFail,omitempty"`
	// SignIn is how `auth login` goes; empty means SignInOK.
	SignIn string `json:"signIn,omitempty"`
	// SignInExitDelay is how long SignInRefusedCode lives after its refusal;
	// zero means a moment.
	SignInExitDelay time.Duration `json:"signInExitDelay,omitempty"`
}

// The values of State.API. Every one but APIOK exits 1.
const (
	APIOK         = "ok"
	APILoggedOut  = "logged-out"  // a login error with no status
	APIRefresh401 = "refresh-401" // 401, while the status still says logged in
	APIEdge403    = "edge-403"
	APIUnreach    = "unreachable"
	APISaveRefuse = "save-refused"
	APIRateLimit  = "rate-limit"
	APIHang       = "hang"
)

// Call is one run of either program.
type Call struct {
	Program string    `json:"program"` // "claude" or "security"
	Args    []string  `json:"args"`
	At      time.Time `json:"at"`
	PID     int       `json:"pid"`
	// Browser and FullSignInLink are BROWSER and CLAUDE_CODE_FULL_SIGN_IN_LINK
	// of an `auth login` call.
	Browser        string `json:"browser,omitempty"`
	FullSignInLink string `json:"fullSignInLink,omitempty"`
}

// Fake is a test's handle on one login state and its call log.
type Fake struct {
	t   testing.TB
	dir string
}

// New makes a logged-in claude.ai state with an unlocked keychain, and builds
// the two programs.
func New(t testing.TB) *Fake {
	t.Helper()
	bins(t)
	f := &Fake{t: t, dir: t.TempDir()}
	f.Update(func(s *State) {
		*s = State{LoggedIn: true, AuthMethod: "claude.ai", Email: "dev@example.com", SubscriptionType: "max"}
	})
	return f
}

// Env returns the variables that point both programs at this state.
func (f *Fake) Env() []string { return []string{DirEnv + "=" + f.dir} }

// BinDir holds the fake `claude` and `security`, to go first on PATH.
func (f *Fake) BinDir() string { return bins(f.t) }

// LookPath finds only the two fakes, so nothing resolves to a real program.
func (f *Fake) LookPath(file string) (string, error) {
	if file != "claude" && file != "security" {
		return "", &exec.Error{Name: file, Err: exec.ErrNotFound}
	}
	return filepath.Join(f.BinDir(), file), nil
}

// Update edits the state under the lock the programs take.
func (f *Fake) Update(edit func(*State)) {
	f.t.Helper()
	if err := Edit(f.dir, edit); err != nil {
		f.t.Fatal(err)
	}
}

// Edit changes the state in a DirEnv directory, for a process that is not a test.
func Edit(dir string, edit func(*State)) error {
	return locked(dir, func(s *State) error { edit(s); return save(dir, *s) })
}

// Calls returns every call, oldest first.
func (f *Fake) Calls() []Call {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.dir, callsFile))
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	var calls []Call
	for line := range bytes.Lines(data) {
		var c Call
		if err := json.Unmarshal(line, &c); err != nil {
			f.t.Fatal(fmt.Errorf("%s: %w", callsFile, err))
		}
		calls = append(calls, c)
	}
	return calls
}

// locked runs fn on the state in dir under an exclusive lock.
func locked(dir string, fn func(*State) error) error {
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	var s State
	data, err := os.ReadFile(filepath.Join(dir, stateFile))
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
	case !os.IsNotExist(err):
		return err
	}
	return fn(&s)
}

func save(dir string, s State) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, stateFile), data, 0o644)
}
