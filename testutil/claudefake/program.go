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
	isTest := len(args) >= 2 && args[0] == "-p" && args[1] == "Reply ok"
	state, set, err := record("claude", args)
	switch {
	case err != nil:
		return fail(err), true
	case isTest && set:
		return testRequest(state.API, stdout), true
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

// hangFor bounds a hung test request, so one nobody stopped does not stay.
const hangFor = time.Minute

// apiError is what a failed test request reports.
type apiError struct {
	name, code string
	status     int
}

var apiErrors = map[string]apiError{
	APILoggedOut:  {name: "authentication_failed"},
	APIRefresh401: {name: "authentication_failed", status: 401},
	APIEdge403:    {name: "authentication_failed", code: "network_edge_blocked", status: 403},
	APIUnreach:    {name: "server_error", code: "connection_failed"},
	APISaveRefuse: {name: "invalid_request", code: "oauth_refresh_store_refused"},
	APIRateLimit:  {name: "rate_limit", status: 429},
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
	if api != "" && api != APIOK {
		failure, known := apiErrors[api]
		if !known {
			return fail(fmt.Errorf("unknown API %q", api))
		}
		var status any // null with no status
		if failure.status != 0 {
			status = failure.status
		}
		assistant["error"], assistant["api_error_status"] = failure.name, status
		result["is_error"], result["api_error_status"] = true, status
		if failure.code != "" {
			assistant["apiError"], result["api_error"] = failure.code, failure.code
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
		line, err := json.Marshal(Call{Program: program, Args: args, At: time.Now().UTC(), PID: os.Getpid()})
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
