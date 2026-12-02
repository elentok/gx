// Package claudelogin holds the Claude login's wire types.
package claudelogin

import "time"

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
