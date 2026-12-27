// Package schema defines the typed ticket-frontmatter data model —
// TicketID, Status, TicketType, the Ticket struct, and Validate — per
// .scratch/ticket-frontmatter/spec.md. It is deliberately its own package
// rather than living in tickets/ticket.go: that package already exports a
// Ticket struct and ParseTicket func for today's legacy bold-line format,
// and a same-named redeclaration in the same package won't compile. A later
// ticket in the ticket-frontmatter epic (which adds frontmatter parsing and
// retires the legacy format) reconciles the two into one.
package schema

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/elentok/gx/events"
)

// TicketID is a validated ticket identifier, e.g. "04", "06b", or "06b1":
// two or more digits, an optional single trailing lowercase letter, and —
// only past that letter — optional trailing digits for one extra nesting
// level (a numeric child of a lettered split, see ticketmove.NextTicketID).
// Real IDs are zero-padded (hence the 2-digit minimum, stricter than the
// spec's literal \d+[a-z]?\d* — a bare "4" is not a real ID seen in
// practice). "06ab" (two letters) and "06b1a" (a letter after a digit
// suffix) don't match: nesting stops one level past a lettered parent.
type TicketID string

var ticketIDRe = regexp.MustCompile(`^\d{2,}[a-z]?\d*$`)

// Valid reports whether id matches the canonical ticket-identifier format.
func (id TicketID) Valid() bool {
	return ticketIDRe.MatchString(string(id))
}

// Status is the ticket lifecycle enum. Unlike the legacy bold-line format,
// there is deliberately no "error" member: an invalid raw string is a
// Validate failure, not a status value. The empty string is not a member
// either — status is required, which is what keeps a hand-authored file with
// no status: and no body from reading as open and becoming schedulable.
type Status string

const (
	// StatusDraft is written down but deliberately not offered to anyone: it
	// never enters an epic's frontier and never renders as open (see
	// tickets.StatusDraft).
	StatusDraft        Status = "draft"
	StatusOpen         Status = "open"
	StatusClaimed      Status = "claimed"
	StatusLegacyAnswer Status = "needs-answer"
	StatusLegacyRepair Status = "needs-repair"
	// StatusPaused is stopped and waiting; PauseReason says why and its class
	// says whether a person answers or repairs. It replaces the two statuses
	// above, which are still written until the read shim is wired in.
	StatusPaused Status = "paused"
	StatusDone   Status = "done"
	// StatusCancelled is terminal like done, but means the ticket was
	// withdrawn: it stops counting as outstanding without claiming the work
	// was performed.
	StatusCancelled Status = "cancelled"
)

var validStatuses = map[Status]bool{
	StatusDraft:        true,
	StatusOpen:         true,
	StatusClaimed:      true,
	StatusLegacyAnswer: true,
	StatusLegacyRepair: true,
	StatusPaused:       true,
	StatusDone:         true,
	StatusCancelled:    true,
}

// retiredStatusReplacements names every status spelling this clean cut
// retired, mapped to the replacement Validate should point a caller at. It
// exists so a hand-authored file still carrying the old spelling is rejected
// with an actionable error instead of the generic "invalid status" every
// other never-valid value gets — the loader must never silently read
// "needs-info"/"needs-attention" as their new equivalents.
var retiredStatusReplacements = map[Status]Status{
	"needs-info":      StatusLegacyAnswer,
	"needs-attention": StatusLegacyRepair,
}

// Valid reports whether s is one of the canonical status values.
func (s Status) Valid() bool {
	return validStatuses[s]
}

// TicketType is the ticket-kind enum (the frontmatter `type` field).
type TicketType string

const (
	TypeResearch  TicketType = "research"
	TypeGrilling  TicketType = "grilling"
	TypePrototype TicketType = "prototype"
	TypeImplement TicketType = "implement"
	// TypeTask is the retired spelling of TypeImplement: Validate rejects it,
	// and only `gx tickets migrate` still reads it, to rewrite it.
	TypeTask       TicketType = "task"
	TypeCodeReview TicketType = "code-review"
	// TypeConflictResolution is system-generated only: gx forks one as a
	// child of a ticket being merged when its cherry-pick hits a conflict (see
	// ralphloop's cherryPickWithConflictResolution). Never authored by a
	// person, and never allocated via a plain `gx tickets add` without
	// `--parent`.
	TypeConflictResolution TicketType = "conflict-resolution"
	// TypePrompt is a one-off prompt run; it never merges a commit.
	TypePrompt TicketType = "prompt"
	// TypeInvestigate is system-generated only: recovery forks one as a commitless
	// child of a paused ticket when a failure needs judgment.
	TypeInvestigate TicketType = "investigate"
	// TypeEvolve is a commitless, top-level-only run of gx-evolve over an epic's
	// retros; it is never forked from another ticket.
	TypeEvolve TicketType = "evolve"
	// TypeMerge rebases an epic's feature branch onto its target, in the feature
	// worktree itself; the commits it makes merge with the epic, not as its own.
	TypeMerge TicketType = "merge"
	// TypeDiagnose is a commitless, top-level-only run of gx-investigate on gx
	// itself, filed by the server (a CPU spike) rather than by recovery.
	TypeDiagnose TicketType = "diagnose"
	// TypeVerify checks the finished epic in a running gx. It is commitless and
	// waits only on the epic's code-review ticket.
	TypeVerify TicketType = "verify"
	// TypeTrunkConflict is system-generated only: "Stash, merge and restore"
	// adds one to the root epic when restoring a person's uncommitted files left
	// conflict markers in the target's checkout. It is commitless and top-level.
	TypeTrunkConflict TicketType = "trunk-conflict"
	// TypeCIFix is system-generated only: the PR flow adds one to the epic when
	// the pull request's CI fails. It is commitless; its fix lands as a commit
	// on the epic branch by the agent, not as a merge of its own.
	TypeCIFix TicketType = "ci-fix"
	// TypePRText is system-generated only: the PR flow adds one to write the
	// pull request's title and description. It is commitless.
	TypePRText TicketType = "pr-text"
	// TypeJudge is system-generated only: a commitless one-off that judges one
	// follow-up.
	TypeJudge TicketType = "judge"
	// TypeMockReview is system-generated only: a commitless ticket that holds an
	// epic for the Person's look at the built screens against its mocks.
	TypeMockReview TicketType = "mock-review"
)

// MinExpectedContextWindow is the smallest non-zero expected_context_window.
const MinExpectedContextWindow = 1000

var validTypes = map[TicketType]bool{
	TypeResearch:           true,
	TypeGrilling:           true,
	TypePrototype:          true,
	TypeImplement:          true,
	TypeCodeReview:         true,
	TypeConflictResolution: true,
	TypePrompt:             true,
	TypeInvestigate:        true,
	TypeEvolve:             true,
	TypeMerge:              true,
	TypeDiagnose:           true,
	TypeVerify:             true,
	TypeTrunkConflict:      true,
	TypeCIFix:              true,
	TypePRText:             true,
	TypeJudge:              true,
	TypeMockReview:         true,
}

// Valid reports whether t is one of the canonical type values.
func (t TicketType) Valid() bool {
	return validTypes[t]
}

// Category classifies what a ticket is about. It is deliberately not called
// kind: `kind: map` already names a different frontmatter field. The empty
// string is valid: it means the ticket carries no category.
type Category string

const (
	CategoryBug  Category = "bug"
	CategoryIdea Category = "idea"
)

// Valid reports whether c is a named category or the empty "absent" value.
func (c Category) Valid() bool {
	return c == "" || c == CategoryBug || c == CategoryIdea
}

// IterationStatus is the per-claim self-report an agent leaves on a ticket
// mid-iteration (see the no-silent-stalls epic). The empty string is a valid
// member: it means no agent has reported this claim yet, not an error — so
// unlike Status, IterationStatus.Valid() accepts "" alongside the named
// values. Enum enforcement for this field is write-conditional (see
// ticket.go's package-level notes and the schema.Validate doc comment): it
// belongs to the CLI write path that sets the field, not to Validate, so a
// hand-authored or future-written file carrying an unrecognized value still
// loads without error.
type IterationStatus string

const (
	IterationStatusWorking  IterationStatus = "working"
	IterationStatusAsking   IterationStatus = "asking"
	IterationStatusFinished IterationStatus = "finished"
	// IterationStatusBlocked records that a sibling blocks the ticket. Only
	// `gx tickets block` writes it.
	IterationStatusBlocked IterationStatus = "blocked"

	// iterationStatusLegacyAnswer is the pre-rename spelling of asking.
	// Reads fold it into asking; writes never emit it.
	iterationStatusLegacyAnswer IterationStatus = "needs-answer"
)

var validIterationStatuses = map[IterationStatus]bool{
	"":                      true,
	IterationStatusWorking:  true,
	IterationStatusAsking:   true,
	IterationStatusFinished: true,
	IterationStatusBlocked:  true,
}

// normalizeIterationStatus folds the legacy needs-answer spelling into asking.
func normalizeIterationStatus(s IterationStatus) IterationStatus {
	if s == iterationStatusLegacyAnswer {
		return IterationStatusAsking
	}
	return s
}

// Valid reports whether s is one of the named values or the empty "absent"
// value.
func (s IterationStatus) Valid() bool {
	return validIterationStatuses[s]
}

// PauseKind records why a ticket was paused: it is the pause event's kind (see
// events.Kind), copied into the in-memory ticket as current state. It is
// cleared on resume/claim; the event keeps the history. The three
// constants are the kinds of the pauses that ask for an answer; a pause for a
// repair carries any other kind in the events enum. Like IterationStatus, the
// empty string is valid: it means no pause has stamped this ticket, not an
// error.
type PauseKind string

const (
	PauseKindBlockedPane  PauseKind = PauseKind(events.BlockedPane)
	PauseKindSelfReported PauseKind = PauseKind(events.SelfReported)
	PauseKindZeroCommit   PauseKind = PauseKind(events.ZeroCommit)
	// PauseKindMergeUnreported is the one repair kind late-finish adoption reads.
	PauseKindMergeUnreported PauseKind = PauseKind(events.MergeUnreported)
)

// Valid reports whether k is an events kind or the empty "absent" value.
func (k PauseKind) Valid() bool {
	return k == "" || events.Kind(k).Valid()
}

// Ticket is the in-memory, typed frontmatter of one ticket file's YAML
// header (see .scratch/ticket-frontmatter/spec.md's Schema section). No
// file I/O or YAML (de)serialization here — that's a later ticket in this
// epic; this type is built and inspected directly in tests.
type Ticket struct {
	ID        TicketID
	Status    Status
	BlockedBy []TicketID
	// Parent records the "this ticket was produced from another" relationship:
	// a mid-flight budget split, or a fix ticket a code-review ticket opened.
	// It is the only direction the edge is stored in — the reverse (a ticket's
	// children) is derived by scanning an epic for tickets pointing at it, so
	// there is no second copy for a fork to forget to update.
	Parent *TicketID
	Type   TicketType
	// ExpectedContextWindow is in full tokens. Non-zero values under
	// MinExpectedContextWindow are rejected: they are K-unit typos.
	ExpectedContextWindow int
	ActualContextWindow   int
	// PrefixTokens is the context every session starts with, stamped by gx.
	// Zero means unstamped.
	PrefixTokens int
	ElapsedTime  int
	// ActualCost is the USD cost of the session(s) that finished this ticket,
	// summed across every assistant turn and priced by each turn's own model
	// (see ralphloop's turnCost). Zero for tickets finished before this field
	// existed, or when the transcript's cost couldn't be computed.
	ActualCost float64
	// ModelCosts splits ActualCost by model. It is stamped with ActualCost; a
	// recorded conversation's share is in no entry.
	ModelCosts  ModelCosts
	Compactions int
	// SessionIDs accumulates the native session id of every claude/codex
	// instance ever launched or reattached for this ticket, oldest first —
	// distinct from the dropped single-value Session field (see
	// MarkDoneWithMetadata's doc comment) in that it appends across
	// reattaches/resumes rather than being overwritten by the latest one.
	SessionIDs []string
	// Commitless declares that a zero-commit iteration finish is intentional
	// for this ticket (e.g. the agent decided no code change was warranted,
	// or a mid-flight split closed it with no work of its own) rather than a
	// stalled/crashed agent. ralph-loop's finishIteration checks it before
	// pausing a zero-commit ticket, and startup reconciliation's
	// classifyDoneTicket skips its merged-commit verification for a done
	// ticket with this set. Prefer IsCommitless over reading this field
	// directly — research/grilling/code-review tickets are commitless by
	// type, without needing the flag set explicitly.
	Commitless bool
	// BehaviourChanged is a fix ticket's report: "yes", "no" or "" when it
	// reported nothing, which is not the same as "no".
	BehaviourChanged string
	// Notify asks the server to send the ticket's ## Result to chat when it
	// merges; pauses notify regardless. Set by a one-off submit's --notify.
	Notify bool
	// Manual marks a merge ticket the manual trigger forked.
	Manual bool
	// NoRecover is `recover: false` in the frontmatter: the server's recovery
	// never acts on this ticket. Stored inverted so the zero value recovers.
	NoRecover bool
	// SkipJudgePace marks a judge the person's own action started: its claim
	// does not wait for the Judge pace. Only the creation of the judge sets it.
	SkipJudgePace bool
	// Unique is a one-off submit's dedupe key: a submit in the same project with
	// the same key is refused while this ticket is not done or cancelled.
	Unique string
	// ScheduledFor is the set time a Schedule meant this run for; only the scheduler writes it.
	ScheduledFor time.Time
	// Agent names the agent that runs the ticket, picked by whoever wrote it.
	// The server reads it at claim; empty or unknown falls back to the queue
	// item's agent, then the project default.
	Agent string
	// ModelRan and ModelExpected are the two model names a model-mismatch pause
	// shows: the model the session ran on, and the one its tier resolved to.
	ModelRan      string
	ModelExpected string
	// TierOverride is a one-time tier (light, worker or strongest) for the
	// ticket's next launch. A resume sets it; the launch reads and clears it.
	TierOverride string
	// LongTicketTurns is the turn count of the current launch when the long-ticket
	// alert fired; zero means it did not. Each launch clears it.
	LongTicketTurns int
	// IterationStatus is the agent's latest self-reported claim state (see
	// the IterationStatus type doc). Never checked by Validate: the enum rule
	// is enforced only by the CLI write path that sets it.
	IterationStatus IterationStatus
	// IterationFinishedAt is when the agent last reported IterationStatus finished
	// through `tickets set`, so late-finish adoption can tell a report made
	// after a pause from one already on file. gx's own finished write
	// (MarkBuiltAwaitingLand) leaves it alone.
	IterationFinishedAt time.Time
	// ClaimedAt is when the ticket last entered claimed; DoneAt is when it
	// entered done. Both are gx-stamped on the status transition and read-only
	// through `tickets set`. A new claim clears DoneAt.
	ClaimedAt time.Time
	DoneAt    time.Time
	// CompletedAt is on old archived one-offs that ended done. Nothing writes
	// it now; readers fall back to it for those tickets.
	CompletedAt time.Time
	// PauseKind records which answer-seeking producer paused this ticket (see
	// the PauseKind type doc). Never checked by Validate, same as
	// IterationStatus.
	PauseKind PauseKind
	// PauseReason is why a Paused ticket is paused (see the PauseReason type
	// doc). Never checked by Validate, same as IterationStatus.
	PauseReason PauseReason
	// Mutes records notification event types that have tripped a throttle for
	// this ticket, oldest first. Machine-written only, same posture as
	// SessionIDs — no `gx tickets set --mutes` flag. EventType's shape is
	// write-conditional (enforced by whatever later writes it), never checked
	// by Validate, same as IterationStatus.
	Mutes []MuteRecord
	// Base is the author's optional override of the derived base: a branch name
	// or a ticket reference. The target is always derived, never stored.
	Base string
	// ResolvedBase is the base (ref + SHA) gx stamped at the last claim.
	// Read-only for authors; never checked by Validate.
	ResolvedBase string
	// Category is the optional bug|idea classification any ticket may carry.
	Category Category
	// ExportedAt is when gx exported this ticket. gx-managed: `tickets set`
	// refuses to write it.
	ExportedAt time.Time
	// CreatedAt and OriginalAddress are stamped once, at creation, by
	// StampCreated; OriginalAddress survives a move to another epic.
	CreatedAt       time.Time
	OriginalAddress OriginalAddresses
	// CancelledAt is when the ticket entered cancelled.
	CancelledAt time.Time
	// TotalTokens is input + output + cache writes + cache reads over every
	// session. A pointer so a stamped zero reads differently from no stamp;
	// ActualCost is stamped whenever TotalTokens is non-nil, so it needs no
	// pointer of its own.
	TotalTokens *int64
	// HadCodex marks a ticket that had a Codex session.
	HadCodex bool
	// Friction is the ticket's friction summary; nil until gx stamps it.
	Friction *FrictionSummary
	// Launch holds one stamp per timed launch of the ticket; empty until gx stamps it.
	Launch []LaunchStamp
	// The judge fields are gx-managed: no `gx tickets set` flag writes them, and
	// the zero value means unset. A follow-up holds all of them but
	// JudgeHarness; a made ticket holds PlainEstimate, Files and JudgeHarness.
	JudgeState  JudgeState
	JudgeResult JudgeResult
	// JudgeCommit is the commit the judge read.
	JudgeCommit string
	// PlainEstimate is the judge's size estimate, before any conversion.
	PlainEstimate int
	// ConvertedSize is the real work a follow-up added to the ticket it joined,
	// kept so it can be subtracted when the follow-up leaves that ticket.
	ConvertedSize int
	Files         []string
	SourceEpics   []string
	// CurrentJudge is the address of the follow-up's current judge ticket.
	CurrentJudge string
	JudgeHarness string
	// UrgentMark is gx-written like the judge fields, and held by a follow-up
	// only. Closing and reopening the follow-up keeps it.
	UrgentMark UrgentMark
}

// JudgeState is what a follow-up itself holds about its judge. Waiting and
// failed have no value on purpose: gx derives them.
type JudgeState string

const (
	JudgeStateJudging JudgeState = "judging"
	JudgeStateAsking  JudgeState = "asking"
	JudgeStateResult  JudgeState = "result"
)

var validJudgeStates = map[JudgeState]bool{
	JudgeStateJudging: true,
	JudgeStateAsking:  true,
	JudgeStateResult:  true,
}

// JudgeResult is the kind of result a judge saved on a follow-up.
type JudgeResult string

const (
	JudgeResultClosedFixed     JudgeResult = "closed-fixed"
	JudgeResultClosedObsolete  JudgeResult = "closed-obsolete"
	JudgeResultClosedDuplicate JudgeResult = "closed-duplicate"
	JudgeResultReady           JudgeResult = "ready"
	JudgeResultBacklog         JudgeResult = "backlog"
	JudgeResultQuestion        JudgeResult = "question"
)

var validJudgeResults = map[JudgeResult]bool{
	JudgeResultClosedFixed:     true,
	JudgeResultClosedObsolete:  true,
	JudgeResultClosedDuplicate: true,
	JudgeResultReady:           true,
	JudgeResultBacklog:         true,
	JudgeResultQuestion:        true,
}

// StampCreated records when the ticket was created and its original address:
// the address it was created under or, for a promoted ticket, the follow-up
// address(es) it came from. Every creation path calls it so the two fields
// never drift apart.
func (t *Ticket) StampCreated(now time.Time, address ...string) {
	t.CreatedAt = now
	t.OriginalAddress = address
}

// MuteRecord is one tripped notification throttle: the event type that
// tripped it and when.
type MuteRecord struct {
	EventType string    `yaml:"event_type" json:"event_type"`
	TrippedAt time.Time `yaml:"tripped_at" json:"tripped_at"`
}

// IsCommitless reports whether t is exempt from merged-commit verification:
// either explicitly flagged Commitless, or a type that never produces
// commits in the first place. TypeResearch and TypeGrilling tickets record
// their deliverable in the ticket body itself; TypeCodeReview reviews the
// epic rather than adding code of its own — none of the three adds a
// commit on the feature branch even when finished correctly, so requiring
// one would misclassify every one of them as a stalled/crashed agent.
// TypeConflictResolution resolves its conflict directly inside the merging
// ticket's own cherry-pick sequence rather than a branch/commit of its own,
// so the same merged-commit verification doesn't apply to it either.
// TypePrototype is deliberately excluded: a prototype can legitimately add
// a real spike/scaffold commit as its actual output, so it stays on the
// crash-recovery path like TypeImplement unless explicitly flagged.
func (t Ticket) IsCommitless() bool {
	return t.Commitless || t.Type == TypeResearch || t.Type == TypeGrilling || t.Type == TypeCodeReview || t.Type == TypeConflictResolution || t.Type == TypePrompt || t.Type == TypeInvestigate || t.Type == TypeEvolve || t.Type == TypeMerge || t.Type == TypeDiagnose || t.Type == TypeVerify || t.Type == TypeTrunkConflict || t.Type == TypeCIFix || t.Type == TypePRText || t.Type == TypeJudge || t.Type == TypeMockReview
}

// IsCollectBody reports whether a verify ticket's body marks it as the collect
// ticket of its round.
func IsCollectBody(body string) bool {
	return hasBodyRole(body, "Role: collect")
}

// IsPartBody reports whether a verify ticket's body marks it as a part of its round.
func IsPartBody(body string) bool {
	return hasBodyRole(body, "Role: part")
}

func hasBodyRole(body, roleLine string) bool {
	for line := range strings.SplitSeq(body, "\n") {
		if strings.TrimSpace(line) == roleLine {
			return true
		}
	}
	return false
}

// ReportedFinished reports a claimed ticket whose agent reported `finished`,
// which nothing has closed yet.
func (t Ticket) ReportedFinished() bool {
	return t.Status == StatusClaimed && t.IterationStatus == IterationStatusFinished
}

// FinishedCommitless reports a ReportedFinished ticket with the explicit
// commitless flag. Only the flag counts, never the type-derived IsCommitless.
func (t Ticket) FinishedCommitless() bool {
	return t.ReportedFinished() && t.Commitless
}

// Validate checks a populated Ticket for well-formedness: a valid id, a
// valid status, a valid type, non-negative numeric fields, and no
// blocked_by/parent entry equal to the ticket's own id. Every failing field
// is reported at once via errors.Join, rather than stopping at the first.
func Validate(t Ticket) error {
	var errs []error

	if !t.ID.Valid() {
		errs = append(errs, fmt.Errorf("id: invalid ticket ID %q", t.ID))
	}
	if !t.Status.Valid() {
		if replacement, retired := retiredStatusReplacements[t.Status]; retired {
			errs = append(errs, fmt.Errorf("status: %q was renamed to %q, run `gx tickets migrate`", t.Status, replacement))
		} else {
			errs = append(errs, fmt.Errorf("status: invalid status %q", t.Status))
		}
	}
	if t.Type == TypeTask {
		errs = append(errs, fmt.Errorf("type: %q was renamed to %q, run `gx tickets migrate`", t.Type, TypeImplement))
	} else if !t.Type.Valid() {
		errs = append(errs, fmt.Errorf("type: invalid type %q", t.Type))
	}
	if t.BehaviourChanged != "" && t.BehaviourChanged != "yes" && t.BehaviourChanged != "no" {
		errs = append(errs, fmt.Errorf("behaviour_changed: must be yes or no, got %q", t.BehaviourChanged))
	}
	if t.ExpectedContextWindow < 0 {
		errs = append(errs, fmt.Errorf("expected_context_window: must be non-negative, got %d", t.ExpectedContextWindow))
	} else if t.ExpectedContextWindow > 0 && t.ExpectedContextWindow < MinExpectedContextWindow {
		errs = append(errs, fmt.Errorf("expected_context_window: %d is under %d; write full tokens (20000), not K (20)", t.ExpectedContextWindow, MinExpectedContextWindow))
	}
	if t.ActualContextWindow < 0 {
		errs = append(errs, fmt.Errorf("actual_context_window: must be non-negative, got %d", t.ActualContextWindow))
	}
	if t.PrefixTokens < 0 {
		errs = append(errs, fmt.Errorf("prefix_tokens: must be non-negative, got %d", t.PrefixTokens))
	}
	if t.ElapsedTime < 0 {
		errs = append(errs, fmt.Errorf("elapsed_time: must be non-negative, got %d", t.ElapsedTime))
	}
	if t.Compactions < 0 {
		errs = append(errs, fmt.Errorf("compactions: must be non-negative, got %d", t.Compactions))
	}
	if t.ActualCost < 0 {
		errs = append(errs, fmt.Errorf("actual_cost: must be non-negative, got %g", t.ActualCost))
	}
	if t.TotalTokens != nil && *t.TotalTokens < 0 {
		errs = append(errs, fmt.Errorf("total_tokens: must be non-negative, got %d", *t.TotalTokens))
	}
	for _, b := range t.BlockedBy {
		if b == t.ID {
			errs = append(errs, fmt.Errorf("blocked_by: self-reference %q", b))
			break
		}
	}
	if t.Parent != nil && *t.Parent == t.ID {
		errs = append(errs, fmt.Errorf("parent: self-reference %q", *t.Parent))
	}
	if !t.Category.Valid() {
		errs = append(errs, fmt.Errorf("category: invalid category %q, want bug or idea", t.Category))
	}
	if !t.UrgentMark.State.Valid() || !t.UrgentMark.By.Valid() {
		errs = append(errs, fmt.Errorf("urgent_mark: invalid state %q or setter %q", t.UrgentMark.State, t.UrgentMark.By))
	}
	if t.Type == TypeEvolve && t.Parent != nil {
		errs = append(errs, fmt.Errorf("parent: an evolve ticket is top-level only, got parent %q", *t.Parent))
	}
	if t.Type == TypeDiagnose && t.Parent != nil {
		errs = append(errs, fmt.Errorf("parent: a diagnose ticket is top-level only, got parent %q", *t.Parent))
	}
	if t.Type == TypeTrunkConflict && t.Parent != nil {
		errs = append(errs, fmt.Errorf("parent: a trunk-conflict ticket is top-level only, got parent %q", *t.Parent))
	}
	if t.Base != "" && t.IsCommitless() {
		errs = append(errs, fmt.Errorf("base: not allowed on a commitless ticket (it has no branch to base)"))
	}

	return errors.Join(errs...)
}
