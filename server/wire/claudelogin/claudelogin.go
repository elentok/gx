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
