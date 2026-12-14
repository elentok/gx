package wire

// LimitSample is one saved reading; times are epoch seconds. UsedPercentage is
// the raw number, not rounded.
type LimitSample struct {
	LimitID        string  `json:"limit_id"`
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"`
	ReceivedAt     int64   `json:"received_at"`
}

// Limit ids in the history.
const (
	LimitIDClaude5h     = "claude-5h"
	LimitIDClaudeWeekly = "claude-weekly"
	// LimitIDClaudeGateway is the gateway Spend limit's card on the Spend page;
	// it has no samples of its own in the limit history.
	LimitIDClaudeGateway = "claude-gateway"
	LimitIDCodex5h       = "codex-5h"
	LimitIDCodexWeekly   = "codex-weekly"
)

// LimitsReportResult answers a limits report: the server ignores the report and
// returns the windows it stores. The refusal fields are set by the client when
// it cannot reach a server.
type LimitsReportResult struct {
	FiveHour *LimitWindow `json:"five_hour,omitempty"`
	SevenDay *LimitWindow `json:"seven_day,omitempty"`
	Refused  bool         `json:"refused,omitempty"`
	Reason   string       `json:"reason,omitempty"`
	Message  string       `json:"message,omitempty"`
}
