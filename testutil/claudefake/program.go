package claudefake

import (
	"encoding/json"
	"errors"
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
func RunClaude(args []string, stdin io.Reader, stdout, stderr io.Writer) (code int, handled bool) {
	isStatus := len(args) >= 2 && args[0] == "auth" && args[1] == "status"
	isTest := len(args) >= 2 && args[0] == "-p" && args[1] == "Reply ok"
	state, set, err := record("claude", args)
	switch {
	case err != nil:
		return fail(err), true
	case isSignIn(args):
		if !set {
			return fail(errors.New("auth login needs " + DirEnv)), true
		}
		return signIn(state, stdin, stdout, stderr), true
	case isTest && set:
		return testRequest(state.API, stdout), true
	case !isStatus:
		return 0, false
	case !set:
		fmt.Fprintln(stdout, unsetStatus)
		return 0, true
	}
	if state.StatusHang {
		if state, err = releaseStatus(state); err != nil {
			return fail(err), true
		}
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

// hangFor bounds a hung test request, so one nobody stopped does not stay.
const hangFor = time.Minute

// APIError is what a failed call to the API reports.
type APIError struct {
	Name, Code string
	// Status is zero with no HTTP status.
	Status int
}

var apiErrors = map[string]APIError{
	APILoggedOut:  {Name: "authentication_failed"},
	APIRefresh401: {Name: "authentication_failed", Status: 401},
	APIEdge403:    {Name: "authentication_failed", Code: "network_edge_blocked", Status: 403},
	APIUnreach:    {Name: "server_error", Code: "connection_failed"},
	APISaveRefuse: {Name: "invalid_request", Code: "oauth_refresh_store_refused"},
	APIRateLimit:  {Name: "rate_limit", Status: 429},
}

// failureFor is the error api stands for; failed is false for a success.
func failureFor(api string) (failure APIError, failed bool, err error) {
	if api == "" || api == APIOK {
		return APIError{}, false, nil
	}
	failure, known := apiErrors[api]
	if !known {
		return APIError{}, false, fmt.Errorf("unknown API %q", api)
	}
	return failure, true, nil
}

// TurnError is the error a turn of the fake interactive claude ends with, read
// without logging a call. APIHang is only the test request's: a turn ignores it.
func TurnError() (failure APIError, failed bool, err error) {
	dir := os.Getenv(DirEnv)
	if dir == "" {
		return APIError{}, false, nil
	}
	var api string
	if err := locked(dir, func(s *State) error { api = s.API; return nil }); err != nil {
		return APIError{}, false, err
	}
	if api == APIHang {
		return APIError{}, false, nil
	}
	return failureFor(api)
}

// hangPoll is how often a hung test request re-reads the state.
const hangPoll = 20 * time.Millisecond

// release waits while the state says APIHang, and returns what it says after.
func release() (string, error) {
	api := APIHang
	for end := time.Now().Add(hangFor); api == APIHang && time.Now().Before(end); time.Sleep(hangPoll) {
		if err := locked(os.Getenv(DirEnv), func(s *State) error { api = s.API; return nil }); err != nil {
			return "", err
		}
	}
	return api, nil
}

// releaseStatus waits while the state says StatusHang, and returns the state after.
func releaseStatus(state State) (State, error) {
	for end := time.Now().Add(hangFor); state.StatusHang && time.Now().Before(end); time.Sleep(hangPoll) {
		if err := locked(os.Getenv(DirEnv), func(s *State) error { state = *s; return nil }); err != nil {
			return state, err
		}
	}
	return state, nil
}

// testRequest prints the stream-json of one `claude -p` run.
func testRequest(api string, stdout io.Writer) int {
	if api == APIHang {
		var err error
		if api, err = release(); err != nil {
			return fail(err)
		}
		if api == APIHang {
			return 1
		}
	}
	out := json.NewEncoder(stdout)
	assistant := map[string]any{"type": "assistant"}
	result := map[string]any{"type": "result", "subtype": "success", "is_error": false}
	code := 0
	failure, failed, err := failureFor(api)
	if err != nil {
		return fail(err)
	}
	if failed {
		var status any // null with no status
		if failure.Status != 0 {
			status = failure.Status
		}
		assistant["error"], assistant["api_error_status"] = failure.Name, status
		result["is_error"], result["api_error_status"] = true, status
		if failure.Code != "" {
			assistant["apiError"], result["api_error"] = failure.Code, failure.Code
		}
		code = 1
	}
	lines := []map[string]any{{"type": "system", "subtype": "init"}, assistant, result}
	if code != 0 {
		retry := map[string]any{"type": "system", "subtype": "api_retry", "error_status": 401, "error": "authentication_failed"}
		lines = []map[string]any{lines[0], retry, assistant, result}
	}
	for _, line := range lines {
		if err := out.Encode(line); err != nil {
			return fail(err)
		}
	}
	return code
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
		call := Call{Program: program, Args: args, At: time.Now().UTC(), PID: os.Getpid()}
		if isSignIn(args) {
			call.Browser, call.FullSignInLink = os.Getenv("BROWSER"), os.Getenv("CLAUDE_CODE_FULL_SIGN_IN_LINK")
		}
		line, err := json.Marshal(call)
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
