// Package claudelogin holds the Claude login's wire types.
package claudelogin

import "time"

// EventClaudeLoginChanged says the snapshot's claude_login changed.
const EventClaudeLoginChanged = "claude-login-changed"

// Refusal reasons of a new Claude session while the login blocks.
const (
	ReasonClaudeLoggedOut      = "claude-logged-out"
	ReasonClaudeKeychainLocked = "claude-keychain-locked"
)

// ReasonClaudeLoginWait refuses a nudge of an agent in a Login hold.
const ReasonClaudeLoginWait = "claude-login-wait"

// LoginHold is why a held Queue agent waits for the Claude login, as the login
// stands now.
type LoginHold string

const (
	LoginHoldLoggedOut      LoginHold = "logged-out"
	LoginHoldKeychainLocked LoginHold = "keychain-locked"
	// LoginHoldError is every other state: unclear, or gx retrying after a
	// successful test.
	LoginHoldError LoginHold = "login-error"
)

// Refusal reasons of the web sign-in routes, beside ReasonClaudeKeychainLocked.
const (
	ReasonSignInChecking = "sign-in-checking"
	ReasonSignInNone     = "no-sign-in"
	ReasonSignInSaved    = "sign-in-saved"
)

// ClaudeSignInState is where a Claude sign-in stands.
type ClaudeSignInState string

const (
	ClaudeSignInStateStarting  ClaudeSignInState = "starting"
	ClaudeSignInStateLink      ClaudeSignInState = "link"
	ClaudeSignInStateChecking  ClaudeSignInState = "checking"
	ClaudeSignInStateBadCode   ClaudeSignInState = "bad-code"
	ClaudeSignInStateSuccess   ClaudeSignInState = "success"
	ClaudeSignInStateFailed    ClaudeSignInState = "failed"
	ClaudeSignInStateExpired   ClaudeSignInState = "expired"
	ClaudeSignInStateLocked    ClaudeSignInState = "locked"
	ClaudeSignInStateCancelled ClaudeSignInState = "cancelled"
)

// ClaudeSignIn is the open sign-in, or the last ended one. Only the web-only
// sign-in routes serve it, as it carries the link.
type ClaudeSignIn struct {
	ID    string            `json:"id"`
	State ClaudeSignInState `json:"state"`
	Link  string            `json:"link,omitempty"`
	// Problem is what Claude said about the code, in the bad-code state.
	Problem string `json:"problem,omitempty"`
	// Reason is why the sign-in failed.
	Reason         string `json:"reason,omitempty"`
	Email          string `json:"email,omitempty"`
	Plan           string `json:"plan,omitempty"`
	TicketsWaiting bool   `json:"tickets_waiting,omitempty"`
}

// ClaudeSignInResult is the answer of every sign-in route.
type ClaudeSignInResult struct {
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// SignIn is absent before the first sign-in.
	SignIn *ClaudeSignIn `json:"sign_in,omitempty"`
}

// ClaudeSignInCode is the body of the code route.
type ClaudeSignInCode struct {
	Code string `json:"code"`
}

// ClaudeLoginState is the state of the Claude login, where gx watches it.
type ClaudeLoginState string

const (
	ClaudeLoginStateLoggedIn       ClaudeLoginState = "logged-in"
	ClaudeLoginStateUnclear        ClaudeLoginState = "unclear"
	ClaudeLoginStateLoggedOut      ClaudeLoginState = "logged-out"
	ClaudeLoginStateKeychainLocked ClaudeLoginState = "keychain-locked"
)

// ClaudeLogin is the snapshot's view of the Claude login.
type ClaudeLogin struct {
	State     ClaudeLoginState `json:"state"`
	Email     string           `json:"email"`
	Plan      string           `json:"plan"`
	ExpiresAt *time.Time       `json:"expires_at,omitempty"`
	Warning   *ClaudeWarning   `json:"warning,omitempty"`
	// SignInOpen says only that a sign-in runs; the sign-in routes serve the rest.
	SignInOpen bool `json:"sign_in_open,omitempty"`
}

// ClaudeCheckOutcome is what "Check again" learned.
type ClaudeCheckOutcome string

const (
	ClaudeCheckOutcomeOK          ClaudeCheckOutcome = "ok"
	ClaudeCheckOutcomeLoggedOut   ClaudeCheckOutcome = "logged-out"
	ClaudeCheckOutcomeStillLocked ClaudeCheckOutcome = "still-locked"
	ClaudeCheckOutcomeUnknown     ClaudeCheckOutcome = "unknown"
)

// ClaudeCheckResult is the answer to "Check again".
type ClaudeCheckResult struct {
	Result  ClaudeCheckOutcome `json:"result"`
	Message string             `json:"message,omitempty"`
	// Email, Plan and TicketsWaiting describe an ok result only. TicketsWaiting
	// is read before the check, which releases the waiting tickets.
	Email          string `json:"email,omitempty"`
	Plan           string `json:"plan,omitempty"`
	TicketsWaiting bool   `json:"tickets_waiting,omitempty"`
}

// ClaudeWarningPhase says where today is against the shown date.
type ClaudeWarningPhase string

const (
	ClaudeWarningPhaseBefore ClaudeWarningPhase = "before"
	ClaudeWarningPhaseToday  ClaudeWarningPhase = "today"
	ClaudeWarningPhasePassed ClaudeWarningPhase = "passed"
)

// ClaudeWarning is the early warning that the Claude login ends soon.
type ClaudeWarning struct {
	Phase ClaudeWarningPhase `json:"phase"`
	// DaysLeft is meaningful in the before phase only, and zero otherwise.
	DaysLeft int `json:"days_left"`
	// ShownDate is YYYY-MM-DD and ShownDateText like "Dec 26", both in the gx
	// computer's time zone.
	ShownDate         string    `json:"shown_date"`
	ShownDateText     string    `json:"shown_date_text"`
	ShownDateStartsAt time.Time `json:"shown_date_starts_at"`
}
