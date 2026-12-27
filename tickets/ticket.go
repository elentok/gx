// Package tickets parses and loads the local markdown issue tracker under
// `.scratch/` (see .ai's issue-tracker-local skill for the on-disk
// conventions), mirroring the role the git package plays for ui/prs.
package tickets

import (
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/tickets/schema"
)

// Ticket is one parsed `<epic>/issues/NN-<slug>.md` file. Number, Title, and
// Path are filled in by the loader from the filename/path; the rest comes
// from parsing the file's frontmatter (see tickets/schema.ParseTicketFromRaw).
type Ticket struct {
	// Number is the numeric portion of the ticket identifier, used for
	// scheduler ordering. Identifier is the full filename prefix, so tickets
	// such as 10a and 10b remain distinct in the UI.
	Number     int
	Identifier string
	Title      string
	Path       string
	// File is the ticket's markdown file when Path holds something else: in
	// the TUI's server mode Path is the ticket's address (what every server
	// verb takes). Empty means Path is the file; see FilePath.
	File string

	Type string
	// BlockedBy holds each "Blocked by:" token as written, e.g. "02" or
	// "04a" (see parseBlockedBy). A bare-number token means the whole
	// number family (Epic.UnresolvedBlockers); a lettered token names one
	// specific sibling.
	BlockedBy []string
	// Parent is the ID of the ticket this one was forked off from
	// (schema.Ticket.Parent) — the only stored direction of the fork edge.
	// A ticket's children are derived by scanning its epic for tickets
	// pointing back at it (Epic.forkChildren).
	Parent *string
	Status string // raw Status: value; "" only for a ticket that failed to load (see ReadErr)
	// Rendered is the status a server computed for this ticket (the TUI's
	// server mode). Nil means none was given, and clients compute it with
	// Epic.RenderedStatus.
	Rendered *RenderedStatus
	Body     string // raw markdown after the leading metadata lines, unmodified

	// ActualContextWindow and ElapsedTime are the finish-time metrics
	// ralphloop/metrics/report_metrics.go stamps into a done
	// ticket's frontmatter. Both zero for a ticket that's never run, or one
	// finished before metrics existed (report.go's readSessionStats found
	// nothing to stamp).
	ActualContextWindow int
	// PrefixTokens mirrors schema.Ticket.PrefixTokens: the context every
	// session starts with. Zero means it was never stamped (see Work).
	PrefixTokens int
	// ExpectedContextWindow mirrors schema.Ticket.ExpectedContextWindow: the
	// ticket author's up-front estimate, shown in the preview only until
	// ActualContextWindow is populated (see ui/tickets/preview_frontmatter.go).
	ExpectedContextWindow int
	ElapsedTime           int
	// ActualCost mirrors schema.Ticket.ActualCost: the USD cost of the
	// session(s) that finished this ticket. Zero for a ticket that's never run,
	// or one finished before this field existed.
	ActualCost float64
	// ModelCosts mirrors schema.Ticket.ModelCosts: ActualCost split by model.
	ModelCosts schema.ModelCosts
	// Compactions mirrors schema.Ticket.Compactions: how many compaction
	// boundaries the final iteration's session crossed.
	Compactions int

	// Commitless mirrors schema.Ticket.Commitless: true means a zero-commit
	// iteration finish is intentional for this ticket, not a stalled agent.
	Commitless bool

	// Category and ExportedAt mirror schema.Ticket's fields of the same name.
	Category    string
	ExportedAt  time.Time
	CompletedAt time.Time

	// The stats fields mirror schema.Ticket's fields of the same name.
	CreatedAt       time.Time
	OriginalAddress schema.OriginalAddresses
	CancelledAt     time.Time
	// SourceEpics mirrors schema.Ticket's field of the same name.
	SourceEpics []string
	// JudgeResult mirrors schema.Ticket's field of the same name.
	JudgeResult schema.JudgeResult
	// PlainEstimate and JudgeHarness mirror schema.Ticket's fields of the same name.
	PlainEstimate int
	JudgeHarness  string
	UrgentMark    schema.UrgentMark // mirrors schema.Ticket.UrgentMark
	TotalTokens   *int64
	HadCodex      bool
	Friction      *schema.FrictionSummary
	// Launch mirrors schema.Ticket.Launch.
	Launch []schema.LaunchStamp

	// Notify mirrors schema.Ticket.Notify.
	Notify bool

	// Manual mirrors schema.Ticket.Manual.
	Manual bool

	// NoRecover and SkipJudgePace mirror schema.Ticket's fields of those names.
	NoRecover     bool
	SkipJudgePace bool

	// Unique mirrors schema.Ticket.Unique. A Schedule's run starts it with
	// ScheduleUniquePrefix.
	Unique string

	ScheduledFor time.Time // mirrors schema.Ticket.ScheduledFor

	// Agent mirrors schema.Ticket.Agent.
	Agent string

	// ModelRan and ModelExpected mirror the schema.Ticket fields of the same name.
	ModelRan      string
	ModelExpected string

	// LongTicketTurns mirrors schema.Ticket.LongTicketTurns.
	LongTicketTurns int

	// PauseReason mirrors schema.Ticket.PauseReason: why a Paused ticket is
	// paused.
	PauseReason schema.PauseReason

	// Mutes mirrors schema.Ticket.Mutes: notification event types that have
	// tripped a throttle for this ticket, oldest first.
	Mutes []schema.MuteRecord

	// ClaimedAt and DoneAt mirror schema.Ticket's fields of the same names.
	ClaimedAt time.Time
	DoneAt    time.Time

	// Base and ResolvedBase mirror schema.Ticket's fields of the same names.
	Base         string
	ResolvedBase string

	// ReadErr is set when the loader found the file (its name matched
	// "NN-<slug>.md") but couldn't read its contents (I/O error). Non-empty
	// means Type/BlockedBy/Status/Body are all zero-valued - there was no
	// content to parse. Distinct from an unrecognized Status: value, which is
	// a successfully-read file.
	ReadErr string

	// Sum is SumBytes of the file content this ticket was parsed from, so a
	// cached load carries it without another read. Empty when ReadErr is set.
	Sum string

	// GraphErr is set when the ticket parsed fine on its own but its Parent
	// edge is invalid in the context of the whole epic — dangling, or closing
	// a cycle (see Epic.ValidateParentGraph). The loader drops the edge and
	// records the reason here; like ReadErr it renders as StatusError, but it
	// stays a separate field because the file itself is readable and valid.
	GraphErr string

	// BlockedByErr is set when a literal blocked_by ref is malformed or names
	// no ticket in the epic (see Epic.CheckBlockedBy). Renders as StatusError.
	BlockedByErr string

	// CycleErr names the wait cycle t's blocked_by closes, set in memory by
	// resolveEpicHold. It is not a fault: t still renders StatusBlocked, and the
	// epic state reads it as Deadlocked rather than Paused.
	CycleErr string
}

// DisplayNumber returns the filename's complete ticket identifier. Tickets
// constructed outside the loader predate Identifier, so fall back to Number
// for those callers.
func (t Ticket) DisplayNumber() string {
	if t.Identifier != "" {
		return t.Identifier
	}
	return strconv.Itoa(t.Number)
}

// doneStatuses is a single-entry set on purpose. It once accepted a wider
// "done family" (resolved/wontfix/closed/implemented); the contracted status
// enum (schema.Status) has exactly one spelling per state, and the loader
// rejects every other value, so those aliases were both unreachable and a
// second, disagreeing status vocabulary sitting next to the canonical one.
var doneStatuses = map[string]bool{
	"done": true,
}

// cancelledStatuses is the raw spelling of the withdrawn terminal state.
var cancelledStatuses = map[string]bool{
	"cancelled": true,
}

// IsCancelled reports whether the ticket's raw Status is cancelled.
func (t Ticket) IsCancelled() bool {
	return cancelledStatuses[strings.ToLower(strings.TrimSpace(t.Status))]
}

// IsTerminal reports whether the ticket is done or cancelled: nothing is left
// to schedule, and it no longer blocks anything that names it.
func (t Ticket) IsTerminal() bool {
	return t.IsDone() || t.IsCancelled()
}

// IsDone reports whether the ticket's raw Status is done. Used for epic
// open/total counts; note that a done ticket whose fork subtree is unfinished
// still renders as StatusWaitingForChildren (see Epic.RenderedStatus).
func (t Ticket) IsDone() bool {
	return doneStatuses[strings.ToLower(strings.TrimSpace(t.Status))]
}

// FinishedAt is when the ticket ended: done_at, else cancelled_at. It is the
// zero time while the ticket is still open.
func (t Ticket) FinishedAt() time.Time {
	if t.DoneAt.IsZero() {
		return t.CancelledAt
	}
	return t.DoneAt
}

// FilePath is the ticket's markdown file: File when set, else Path.
func (t Ticket) FilePath() string {
	if t.File != "" {
		return t.File
	}
	return t.Path
}
