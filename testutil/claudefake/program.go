package claudefake

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// unsetStatus is what `auth status` prints with no state directory.
const unsetStatus = `{"loggedIn":true,"authMethod":"api_key"}`

// status is the JSON of `auth status --json`.
type status struct {
	LoggedIn         bool       `json:"loggedIn"`
	AuthMethod       string     `json:"authMethod"`
	LoginExpiresAt   *time.Time `json:"loginExpiresAt"`
	Email            string     `json:"email"`
	SubscriptionType string     `json:"subscriptionType"`
}

// RunClaude is the fake claude's login side. Every run is logged; handled is
// false when args are not a login command, and the caller carries on.
func RunClaude(args []string, stdout io.Writer) (code int, handled bool) {
	isStatus := len(args) >= 2 && args[0] == "auth" && args[1] == "status"
	state, set, err := record("claude", args)
	switch {
	case err != nil:
		return fail(err), true
	case !isStatus:
		return 0, false
	case !set:
		fmt.Fprintln(stdout, unsetStatus)
		return 0, true
	}
	if !state.LoggedIn {
		code = 1
	}
	if state.StatusFails {
		fmt.Fprintln(stdout, "claudefake: auth status failed")
		return code, true
	}
	out := status{AuthMethod: "none"}
	if state.LoggedIn {
		out = status{true, state.AuthMethod, state.LoginExpiresAt, state.Email, state.SubscriptionType}
	}
	if err := json.NewEncoder(stdout).Encode(out); err != nil {
		return fail(err), true
	}
	return code, true
}

// RunSecurity is the whole fake `security`. Any command but the keychain check
// does nothing and succeeds.
func RunSecurity(args []string) int {
	state, _, err := record("security", args)
	if err != nil {
		return fail(err)
	}
	if len(args) > 0 && args[0] == "show-keychain-info" {
		return state.KeychainExit
	}
	return 0
}

// record logs the call and reads the state. With DirEnv unset it does neither,
// and set is false.
func record(program string, args []string) (state State, set bool, err error) {
	dir := os.Getenv(DirEnv)
	if dir == "" {
		return State{}, false, nil
	}
	err = locked(dir, func(s *State) error {
		state = *s
		line, err := json.Marshal(Call{Program: program, Args: args, At: time.Now().UTC()})
		if err != nil {
			return err
		}
		log, err := os.OpenFile(filepath.Join(dir, callsFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		defer log.Close()
		_, err = log.Write(append(line, '\n'))
		return err
	})
	return state, true, err
}

// fail reports a broken fake with an exit code no scripted answer uses.
func fail(err error) int {
	fmt.Fprintln(os.Stderr, "claudefake:", err)
	return 70
}
