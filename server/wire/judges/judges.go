// Package judges holds the wire types of a Judge's reads, its ready signal and
// its result.
package judges

// PartLimit is the largest size of one assignment part, in bytes.
const PartLimit = 40_000

// HistoryLimit is the largest size of one history read, in bytes, before the
// line that says it was cut.
const HistoryLimit = 8_000

// MinQuestionOptions and MaxQuestionOptions bound the options of a Judge's
// question.
const (
	MinQuestionOptions = 2
	MaxQuestionOptions = 4
)

// Refusal reasons.
const (
	ReasonUnknownJudge     = "unknown-judge"
	ReasonPartOutOfRange   = "judge-part-out-of-range"
	ReasonUnlistedTicket   = "judge-ticket-unlisted"
	ReasonTicketGone       = "judge-ticket-gone"
	ReasonNoGit            = "judge-history-no-git"
	ReasonNoCommit         = "judge-history-no-commit"
	ReasonBadPath          = "judge-history-bad-path"
	ReasonBadCommit        = "judge-history-bad-commit"
	ReasonHistoryFailed    = "judge-history-failed"
	ReasonWrongFollowUp    = "judge-wrong-follow-up"
	ReasonNotCurrent       = "judge-not-current"
	ReasonAlreadySubmitted = "judge-already-submitted"
	ReasonBadResult        = "judge-bad-result"
)

// The names of the gx tools of a Judge.
const (
	ToolReadAssignment = "read_assignment"
	ToolSubmitResult   = "submit_result"
	ToolOpenTicket     = "open_ticket"
	ToolGitHistory     = "git_history"
)

// Tools lists the gx tools a Judge gets, or why the list was refused.
type Tools struct {
	Refused bool     `json:"refused,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	Message string   `json:"message,omitempty"`
	Tools   []string `json:"tools,omitempty"`
}

// Refusal reports the refusal, if any.
func (t Tools) Refusal() (bool, string, string) { return t.Refused, t.Reason, t.Message }

// Refuse is a refused Tools.
func (Tools) Refuse(reason, message string) Tools {
	return Tools{Refused: true, Reason: reason, Message: message}
}

// ReadyRequest says that a Judge's gx tools are up.
type ReadyRequest struct {
	Judge string `json:"judge"`
}

// Ready answers a ready signal: empty when recorded, else why it was refused.
type Ready struct {
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// Refusal reports the refusal, if any.
func (r Ready) Refusal() (bool, string, string) { return r.Refused, r.Reason, r.Message }

// Refuse is a refused Ready.
func (Ready) Refuse(reason, message string) Ready {
	return Ready{Refused: true, Reason: reason, Message: message}
}

// SubmitRequest hands in the result of the follow-up a Judge is bound to.
type SubmitRequest struct {
	Judge    string `json:"judge"`
	FollowUp string `json:"followUp"`
	Result   Result `json:"result"`
}

// Submit answers a submit: empty when saved, else why it was refused.
type Submit struct {
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// Refusal reports the refusal, if any.
func (s Submit) Refusal() (bool, string, string) { return s.Refused, s.Reason, s.Message }

// Refuse is a refused Submit.
func (Submit) Refuse(reason, message string) Submit {
	return Submit{Refused: true, Reason: reason, Message: message}
}

// ResultKind is what a Judge decided. It is not the saved schema.JudgeResult,
// which also tells why a follow-up was closed.
type ResultKind string

// The result kinds.
const (
	ResultClose         ResultKind = "close"
	ResultReady         ResultKind = "ready"
	ResultReadyQuestion ResultKind = "ready_question"
	ResultBacklog       ResultKind = "backlog"
)

// CloseReason is why a Judge closes a follow-up.
type CloseReason string

// The close reasons.
const (
	CloseFixed     CloseReason = "fixed"
	CloseObsolete  CloseReason = "obsolete"
	CloseDuplicate CloseReason = "duplicate"
)

// BacklogType is the kind of backlog ticket a follow-up becomes.
type BacklogType string

// The backlog types.
const (
	BacklogGrilling BacklogType = "grilling"
	BacklogResearch BacklogType = "research"
)

// Result is the one result of a follow-up. Result and Evidence are always set;
// each other field belongs to the kinds its comment names.
type Result struct {
	Result   ResultKind `json:"result"`
	Evidence string     `json:"evidence"`

	// close
	CloseReason CloseReason `json:"closeReason,omitempty"`
	// DuplicateOf is the address of the ticket that is kept.
	DuplicateOf string `json:"duplicateOf,omitempty"`

	// ready and ready_question
	Parts []Part `json:"parts,omitempty"`
	// SameCause is an older ready ticket with the same cause, when there is one.
	SameCause string `json:"sameCause,omitempty"`
	// Decisions are the choices the Judge made alone.
	Decisions []string `json:"decisions,omitempty"`

	// ready_question
	Question *Question `json:"question,omitempty"`

	// backlog; Backlog is empty only when the project has no Backlog.
	BacklogType   BacklogType `json:"backlogType,omitempty"`
	Backlog       string      `json:"backlog,omitempty"`
	OpenQuestions []string    `json:"openQuestions,omitempty"`
}

// Part is one ticket a ready result proposes.
type Part struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Estimate is in tokens.
	Estimate int      `json:"estimate"`
	Files    []string `json:"files,omitempty"`
	// BlockedBy holds the positions, counted from 1, of earlier parts.
	BlockedBy []int `json:"blockedBy,omitempty"`
}

// Question is what a ready_question result asks the person.
type Question struct {
	Text        string   `json:"text"`
	Options     []string `json:"options"`
	Recommended string   `json:"recommended"`
}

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
