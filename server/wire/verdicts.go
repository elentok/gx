package wire

// EventExplainVerdictChange streams when a queued ticket's explain verdict
// moves to a different word. Address is the ticket; clients re-explain it.
const EventExplainVerdictChange = "explain-verdict-change"

// Verdicts only the server's queue and slot state can give. The rest are the
// scheduler's own decision words (blocked, stalled, done, error, claimed, ...).
const (
	VerdictEligible             = "eligible"
	VerdictWaitingInQueue       = "waiting in queue"
	VerdictConcurrencyCap       = "concurrency cap"
	VerdictNotQueued            = "not queued"
	VerdictRateLimited          = "rate-limited"
	VerdictClaudeLoggedOut      = "waiting for Claude login"
	VerdictClaudeKeychainLocked = "waiting: the keychain on the gx Mac is locked"
	VerdictClaudeLoginError     = "Claude login error"

	// These start the usage-gate and Judge pace verdicts; the web shows its
	// override button on the usage ones only.
	VerdictUsagePrefixClaude = "Claude usage: "
	VerdictUsagePrefixCodex  = "Codex usage: "
	VerdictJudgePacePrefix   = "Judge pace: "

	VerdictWaitingOnAnswer    = "waiting on answer"
	VerdictWaitingReleased    = "waiting (slot released)"
	VerdictWaitingReleaseCapd = "waiting (slot held, release cap reached)"
)

// LaunchStep is the step a launching run is in: its label and its 1-based
// place among Total steps. The zero value means no launch runs.
type LaunchStep struct {
	Label    string `json:"label"`
	Position int    `json:"position"`
	Total    int    `json:"total"`
}

// PendingRow is a queued or held ticket with its explain verdict.
type PendingRow struct {
	Address string `json:"address"`
	Agent   string `json:"agent"`
	Verdict string `json:"verdict"`
	Reason  string `json:"reason,omitempty"`
}
