// Package judges holds the wire types of a Judge's reads.
package judges

// PartLimit is the largest size of one assignment part, in bytes.
const PartLimit = 40_000

// Refusal reasons.
const (
	ReasonUnknownJudge   = "unknown-judge"
	ReasonPartOutOfRange = "judge-part-out-of-range"
	ReasonUnlistedTicket = "judge-ticket-unlisted"
	ReasonTicketGone     = "judge-ticket-gone"
)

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
