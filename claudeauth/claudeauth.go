// Package claudeauth holds what the server, the runners and the transcript
// readers share about the Claude login. It imports no gx package. See
// docs/specs/logout.md.
package claudeauth

// State is the state of the Claude login.
type State string

const (
	StateNotApplicable State = "not-applicable"
	StateLoggedIn      State = "logged-in"
	StateUnclear       State = "unclear"
	StateLoggedOut     State = "logged-out"
	StateLocked        State = "keychain-locked"
)

// Blocking reports whether claude cannot work in this state.
func (s State) Blocking() bool { return s == StateLoggedOut || s == StateLocked }

// Snapshot is the login state with the counters a consumer compares to learn
// what happened since its last look. The counters are saved and only grow.
type Snapshot struct {
	State    State
	Blocking bool
	// Releases counts the ends of a blocking state, and the tests that succeeded
	// in the unclear state.
	Releases uint64
	// Successes counts the successful tests.
	Successes uint64
	// Blocks counts the blocking states declared, a change of kind included.
	Blocks uint64
}

// IsLoginError reports whether an error claude reported means the login does
// not work. name is its `error`, code its `api_error`, and status the HTTP
// status, zero when there is none.
func IsLoginError(name, code string, status int) bool {
	// First, because an edge block can carry a login error's name.
	if code == "network_edge_blocked" || status == 403 {
		return false
	}
	return code == "oauth_refresh_store_refused" || status == 401 || name == "authentication_failed"
}
