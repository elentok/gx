// Package followuplist holds the wire types of the Follow-ups page. They sit in a
// package of their own because server/wire is at its size limit.
package followuplist

import (
	"fmt"
	"net/url"
	"strconv"
	"time"
)

// FollowUpDefaultLimit is the number of results a query that names no limit returns.
const FollowUpDefaultLimit = 50

// FollowUpQuery selects the follow-ups of the list. Projects combine with OR,
// and Text narrows what they select.
type FollowUpQuery struct {
	Projects []string `json:"projects,omitempty"`
	// Text keeps the rows and results whose title or follow-up number (the last
	// segment of the address) contains it, ignoring case and surrounding spaces.
	// It narrows neither the counts, the project list nor the Ready epics.
	Text string `json:"text,omitempty"`
	// Limit is the result count, 0 is FollowUpDefaultLimit. The open groups are never cut.
	Limit int `json:"limit,omitempty"`
}

// Values is the query's URL form, the one ParseQuery reads.
func (q FollowUpQuery) Values() url.Values {
	v := url.Values{"project": q.Projects}
	if q.Text != "" {
		v.Set("text", q.Text)
	}
	if q.Limit != 0 {
		v.Set("limit", strconv.Itoa(q.Limit))
	}
	return v
}

// ParseQuery reads a query from the request's URL values.
func ParseQuery(v url.Values) (FollowUpQuery, error) {
	q := FollowUpQuery{Projects: v["project"], Text: v.Get("text")}
	if raw := v.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			return FollowUpQuery{}, fmt.Errorf("limit %q is not a positive number", raw)
		}
		q.Limit = n
	}
	return q, nil
}

// FollowUpState is where an open follow-up stands with its judge.
type FollowUpState string

const (
	FollowUpStateAsking  FollowUpState = "asking"
	FollowUpStateFailed  FollowUpState = "failed"
	FollowUpStateJudging FollowUpState = "judging"
	FollowUpStateWaiting FollowUpState = "waiting"
)

// FollowUpList is the Follow-ups page. Each open group is oldest first by its
// rows' Since and never cut, and Waiting puts its urgent rows first; Results are
// newest first. GET /v1/follow-ups.
type FollowUpList struct {
	// Asking needs the person's answer.
	Asking  []FollowUpRow `json:"asking"`
	Failed  []FollowUpRow `json:"failed"`
	Judging []FollowUpRow `json:"judging"`
	Waiting []FollowUpRow `json:"waiting"`
	// Results are the closed and promoted follow-ups, and those in a backlog.
	Results []FollowUpResult `json:"results"`
	// ResultTotal counts every result, on the page or not.
	ResultTotal int `json:"result_total"`
	// Questions, Failures and InProgress (judging plus waiting) count the filtered
	// projects' open follow-ups.
	Questions  int `json:"questions"`
	Failures   int `json:"failures"`
	InProgress int `json:"in_progress"`
	// Projects lists every project with follow-ups, whatever the query.
	Projects []string `json:"projects"`
	// ReadyEpics are the filtered projects' open Ready epics.
	ReadyEpics []ReadyEpicCount `json:"ready_epics"`
}

// FollowUpQuestion is the judge's question to the person.
type FollowUpQuestion struct {
	Text        string   `json:"text"`
	Options     []string `json:"options"`
	Recommended string   `json:"recommended"`
}

// FollowUpRow is one open follow-up. Since is when it was asked, failed, started
// judging or, while it waits, filed.
type FollowUpRow struct {
	Address string `json:"address"`
	Project string `json:"project"`
	Title   string `json:"title"`
	// Problem is the first paragraph of the follow-up's Problem section, empty when it has none.
	Problem string        `json:"problem,omitempty"`
	State   FollowUpState `json:"state"`
	Since   time.Time     `json:"since,omitzero"`
	// Judge is the address of the current judge, empty while it waits unstarted.
	Judge string `json:"judge,omitempty"`
	// Question is set on an asking row.
	Question *FollowUpQuestion `json:"question,omitempty"`
	// Reason is why a failed row failed.
	Reason string `json:"reason,omitempty"`
	// WaitingOn names the source epics (project:epic) that still hold the judge back.
	WaitingOn []string `json:"waiting_on,omitempty"`
	// PaceCause and NextStart are set on a waiting row whose unclaimed judge the
	// Judge pace holds: why, and when it stops holding.
	PaceCause FollowUpPaceCause `json:"pace_cause,omitempty"`
	NextStart time.Time         `json:"next_start,omitzero"`
	// Urgent is set on a follow-up marked urgent now. UrgentBy is who marked it
	// and UrgentReason the agent's one line; a Person's mark has no reason.
	Urgent       bool             `json:"urgent,omitempty"`
	UrgentBy     FollowUpUrgentBy `json:"urgent_by,omitempty"`
	UrgentReason string           `json:"urgent_reason,omitempty"`
}

// FollowUpUrgentBy is who marked a follow-up urgent.
type FollowUpUrgentBy string

const (
	FollowUpUrgentByAgent  FollowUpUrgentBy = "agent"
	FollowUpUrgentByPerson FollowUpUrgentBy = "person"
)

// FollowUpPaceCause is the limit or mark of the Judge pace that holds a judge.
type FollowUpPaceCause string

const (
	FollowUpPaceCauseHourlyLimit  FollowUpPaceCause = "hourly-limit"
	FollowUpPaceCauseFiveHourMark FollowUpPaceCause = "five-hour-mark"
	FollowUpPaceCauseWeeklyMark   FollowUpPaceCause = "weekly-mark"
	FollowUpPaceCauseSpendMark    FollowUpPaceCause = "spend-mark"
)

// EventFollowUpPaceChanged streams, with no address, when the Judge pace's answer
// for a harness changes: a hold starts, ends, moves or changes its cause.
const EventFollowUpPaceChanged = "follow-up-pace-changed"

// FollowUpOutcome is what became of a result.
type FollowUpOutcome string

const (
	FollowUpOutcomeReady      FollowUpOutcome = "ready"
	FollowUpOutcomeBacklog    FollowUpOutcome = "backlog"
	FollowUpOutcomeFixed      FollowUpOutcome = "fixed"
	FollowUpOutcomeDuplicate  FollowUpOutcome = "duplicate"
	FollowUpOutcomeObsolete   FollowUpOutcome = "obsolete"
	FollowUpOutcomeNotWorthIt FollowUpOutcome = "not-worth-it"
)

// FollowUpResult is a follow-up a judge decided.
type FollowUpResult struct {
	Address string          `json:"address"`
	Project string          `json:"project"`
	Title   string          `json:"title"`
	Outcome FollowUpOutcome `json:"outcome"`
	// At is when it was archived or moved.
	At time.Time `json:"at,omitzero"`
	// Reopenable is true for a fixed, duplicate or obsolete result.
	Reopenable bool `json:"reopenable"`
	// Detail is the evidence of a closed result, or the ticket address of a
	// ready or backlog one.
	Detail string `json:"detail,omitempty"`
	// Ticket is the ready or backlog ticket that holds the follow-up.
	Ticket string `json:"ticket,omitempty"`
	// DecidedByAgent is set on a ready result when the judge made decisions alone.
	DecidedByAgent bool `json:"decided_by_agent,omitempty"`
}

// ReadyEpicCount is a project's open Ready epic and the follow-ups it holds.
type ReadyEpicCount struct {
	Project string `json:"project"`
	// Address is project:epic.
	Address   string `json:"address"`
	FollowUps int    `json:"follow_ups"`
	// Full is set once the epic reached the project's ticket limit.
	Full bool `json:"full"`
}

// KeptTicket is one ticket a Duplicate close can keep.
type KeptTicket struct {
	Address string `json:"address"`
	Title   string `json:"title"`
}

// KeptTickets is what a follow-up's Duplicate close can keep: a read answer.
type KeptTickets struct {
	Refused bool         `json:"refused,omitempty"`
	Reason  string       `json:"reason,omitempty"`
	Message string       `json:"message,omitempty"`
	Tickets []KeptTicket `json:"tickets"`
}

// Refusal reports the refusal, if any.
func (k KeptTickets) Refusal() (bool, string, string) { return k.Refused, k.Reason, k.Message }

// Refuse is a refused KeptTickets.
func (KeptTickets) Refuse(reason, message string) KeptTickets {
	return KeptTickets{Refused: true, Reason: reason, Message: message, Tickets: []KeptTicket{}}
}

// BacklogChoices is the Backlogs a follow-up can move to, the default one
// included when the project has none: a read answer.
type BacklogChoices struct {
	Refused  bool     `json:"refused,omitempty"`
	Reason   string   `json:"reason,omitempty"`
	Message  string   `json:"message,omitempty"`
	Backlogs []string `json:"backlogs"`
}

// Refusal reports the refusal, if any.
func (b BacklogChoices) Refusal() (bool, string, string) { return b.Refused, b.Reason, b.Message }

// Refuse is a refused BacklogChoices.
func (BacklogChoices) Refuse(reason, message string) BacklogChoices {
	return BacklogChoices{Refused: true, Reason: reason, Message: message, Backlogs: []string{}}
}
