// Package judges holds the wire types of a Judge's reads.
package judges

// PartLimit is the largest size of one assignment part, in bytes.
const PartLimit = 40_000

// HistoryLimit is the largest size of one history read, in bytes, before the
// line that says it was cut.
const HistoryLimit = 8_000

// Refusal reasons.
const (
	ReasonUnknownJudge   = "unknown-judge"
	ReasonPartOutOfRange = "judge-part-out-of-range"
	ReasonUnlistedTicket = "judge-ticket-unlisted"
	ReasonTicketGone     = "judge-ticket-gone"
	ReasonNoGit          = "judge-history-no-git"
	ReasonNoCommit       = "judge-history-no-commit"
	ReasonBadPath        = "judge-history-bad-path"
	ReasonBadCommit      = "judge-history-bad-commit"
	ReasonHistoryFailed  = "judge-history-failed"
)

// HistoryRequest asks for the git history behind the commit a Judge's follow-up
// stores. Without Commit it lists recent commits, optionally of Paths; with
// Commit it shows that commit's message and changed files, and its patch when
// Patch is set.
type HistoryRequest struct {
	Judge  string   `json:"judge"`
	Commit string   `json:"commit,omitempty"`
	Paths  []string `json:"paths,omitempty"`
	Patch  bool     `json:"patch,omitempty"`
	// Limit is how many commits a list holds; 0 means the default.
	Limit int `json:"limit,omitempty"`
}

// History is the text of a history read, or why it was refused.
type History struct {
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	Text    string `json:"text,omitempty"`
}

// Refusal reports the refusal, if any.
func (h History) Refusal() (bool, string, string) { return h.Refused, h.Reason, h.Message }

// Refuse is a refused History.
func (History) Refuse(reason, message string) History {
	return History{Refused: true, Reason: reason, Message: message}
}

// AssignmentRequest asks for one part, counted from 1, of a Judge's assignment.
type AssignmentRequest struct {
	Judge string `json:"judge"`
	Part  int    `json:"part"`
}

// Assignment is one part of a Judge's assignment, or why it was refused.
type Assignment struct {
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	Part    int    `json:"part,omitempty"`
	Parts   int    `json:"parts,omitempty"`
	Text    string `json:"text,omitempty"`
}

// Refusal reports the refusal, if any.
func (a Assignment) Refusal() (bool, string, string) { return a.Refused, a.Reason, a.Message }

// Refuse is a refused Assignment.
func (Assignment) Refuse(reason, message string) Assignment {
	return Assignment{Refused: true, Reason: reason, Message: message}
}

// LinkedTicket is the text of a ticket an assignment lists, or why it was refused.
type LinkedTicket struct {
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
	Address string `json:"address,omitempty"`
	Text    string `json:"text,omitempty"`
}

// Refusal reports the refusal, if any.
func (t LinkedTicket) Refusal() (bool, string, string) { return t.Refused, t.Reason, t.Message }

// Refuse is a refused LinkedTicket.
func (LinkedTicket) Refuse(reason, message string) LinkedTicket {
	return LinkedTicket{Refused: true, Reason: reason, Message: message}
}
