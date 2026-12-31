package wire

import (
	"time"

	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/tickets/ticketlog"
)

// QueueItem is one queued ticket and the agent it will run under.
type QueueItem struct {
	Address string `json:"address"`
	Agent   string `json:"agent"`
	// EnqueuedAt is set by the server on enqueue, never taken from a client. Items
	// from a queue file written before the field existed have none.
	EnqueuedAt time.Time `json:"enqueued_at,omitzero"`
}

// QueueResult is what every queue write returns: the queue after the write, or
// a refusal (the queue is then untouched).
type QueueResult struct {
	Queue []QueueItem `json:"queue,omitempty"`
	// Mode is set by pause, resume and flush: running or paused.
	Mode QueueMode `json:"mode,omitempty"`
	// ExtraUsage warns an enqueue that the account auto-purchases extra usage.
	ExtraUsage bool `json:"extra_usage,omitempty"`
	// Merged, MergeTicket and Paused are an epic merge's outcome: a direct merge,
	// the merge ticket it forked, or a root pause with PauseKind and Message.
	Merged      bool   `json:"merged,omitempty"`
	MergeTicket string `json:"merge_ticket,omitempty"`
	// Rebased is a retried pull request rebase that gx pushed with no ticket.
	Rebased bool `json:"rebased,omitempty"`
	// TrunkConflict is the address of the trunk-conflict ticket "Stash, merge and
	// restore" added.
	TrunkConflict string `json:"trunk_conflict,omitempty"`
	// Reopened is the new address of a reopened follow-up.
	Reopened string `json:"reopened,omitempty"`
	// Closed is the archived address of a closed follow-up.
	Closed string `json:"closed,omitempty"`
	// Moved is the Backlog address of a follow-up moved out of a Ready epic.
	Moved string `json:"moved,omitempty"`
	// RemoteCommits: the push-again preview, "<short sha> <subject> (<author>)" each.
	RemoteCommits []string                      `json:"remote_commits,omitempty"`
	RebasePreview *rebaseprogress.RebasePreview `json:"rebase_preview,omitempty"`
	Paused        bool                          `json:"parked,omitempty"`
	PauseKind     string                        `json:"park_kind,omitempty"`
	// Outcome is an answer's result: delivered or adopted. A successful ask
	// carries the recorded Question; a stale refusal carries the current
	// Question and its State token.
	Outcome  string              `json:"outcome,omitempty"`
	Question *ticketlog.LogEvent `json:"question,omitempty"`
	State    string              `json:"state,omitempty"`
	Refused  bool                `json:"refused,omitempty"`
	Reason   string              `json:"reason,omitempty"`
	Message  string              `json:"message,omitempty"`
}

// QueueRequest is the body of the queue writes; each uses the fields it needs.
type QueueRequest struct {
	Address string `json:"address"`
	Agent   string `json:"agent,omitempty"`
	// Position is the 1-based slot a move puts the ticket in.
	Position int `json:"position,omitempty"`
	// Project and Items are what a replace swaps in.
	Project string      `json:"project,omitempty"`
	Items   []QueueItem `json:"items,omitempty"`
	// PauseReason is the one-line reason a pause writes into the ticket.
	PauseReason string `json:"park_reason,omitempty"`
	// Stop lets a cancel stop the live pane of a claimed ticket instead of refusing.
	Stop bool `json:"stop,omitempty"`
	// Front makes an add merge at the head of the queue instead of the tail.
	Front bool `json:"front,omitempty"`
	// Confirm accepts what Attach PR asks about: the PR is already merged.
	Confirm bool `json:"confirm,omitempty"`
	// Text is what a nudge types into the live pane.
	Text string `json:"text,omitempty"`
	// Verb is the action a recommend stores; Text carries its diagnosis.
	Verb string `json:"verb,omitempty"`
	// Decision is allow or deny, for answering a blocked permission request.
	Decision string `json:"decision,omitempty"`
	// RequestID names the permission request a decision answers; empty answers whatever is open (the TUI and CLI).
	RequestID string `json:"request_id,omitempty"`
	// Choice, Note, State and Source are an answer's choice (an option id, yes or
	// no), its note, the state token of the question it answers and where it
	// came from. The server sets Source from the request's origin and ignores
	// the body. A free-text answer uses Text.
	Choice string `json:"choice,omitempty"`
	Note   string `json:"note,omitempty"`
	// CloseReason and Kept are a follow-up close's reason (not-worth-it, fixed,
	// obsolete or duplicate) and, for a duplicate, the kept ticket's address.
	CloseReason string `json:"close_reason,omitempty"`
	Kept        string `json:"kept,omitempty"`
	// Backlog is the Backlog a ready-move moves to; empty picks the first.
	Backlog string `json:"backlog,omitempty"`
	// Huh answers with the fixed Huh? message instead of a choice or text.
	Huh    bool   `json:"huh,omitempty"`
	Urgent *bool  `json:"urgent,omitempty"`
	State  string `json:"state,omitempty"`
	Source string `json:"source,omitempty"`
	// On is the address of the ticket a block report names as the blocker.
	On string `json:"on,omitempty"`
}

// Refusal reasons of the queue writes. Stable: clients switch on them.
const (
	// ReasonServerNotRunning is produced by the CLI, never the server.
	ReasonServerNotRunning = "server-not-running"
	ReasonUnknownTicket    = "unknown-ticket"
	ReasonOneOffFinished   = "one-off-finished" // an aged-out one-off is read-only
	ReasonOldAddress       = "old-address"      // see tickets.Location.FollowedRefusal
	ReasonInvestigateStop  = "investigate-stop"
	ReasonEpicRemoved      = "epic-removed" // gx's own add refused: a person removed the epic
	ReasonInvalidAddress   = "invalid-address"
	ReasonInvalidAgent     = "invalid-agent"
	ReasonBlockedByCycle   = "blocked-by-cycle"
	ReasonAlreadyQueued    = "already-queued"
	ReasonNotQueued        = "not-queued"
	ReasonBadPosition      = "bad-position"
	ReasonTicketLive       = "ticket-live"
	ReasonMapEpic          = "map-epic"
	ReasonBacklogEpic      = "backlog-epic"
	ReasonInitiativeEpic   = "initiative-epic"
	ReasonNoOpenTickets    = "no-open-tickets"
	ReasonEpicDraft        = "epic-draft"
	ReasonEpicNotOpen      = "epic-not-open"
	ReasonFollowUpsEpic    = "follow-ups-epic"
	ReasonAlreadyMerged    = "already-merged"
	ReasonMergePending     = "merge-pending"
	ReasonNotComplete      = "not-complete"
	ReasonBranchMissing    = "branch-missing"
	ReasonOneOffsEpic      = "one-offs-epic"
	ReasonNotDirtyTrunk    = "not-dirty-trunk"
	ReasonLocalAhead       = "local-ahead"
	ReasonNeedsRebase      = "needs-rebase"
	ReasonHasPR            = "has-pr"
	ReasonPROpenFailed     = "pr-open-failed"
	ReasonMergeProject     = "merge-project" // the project merges locally, so no PR
	ReasonNotOpeningPR     = "not-opening-pr"
	ReasonNoPR             = "no-pr"
	ReasonPRClosed         = "pr-closed"
	ReasonWrongBase        = "wrong-base"
	ReasonMergeTicketOpen  = "merge-ticket-open"
	ReasonConfirmNeeded    = "confirm-needed"
)

// EventQueueChanged is emitted once per queue write; Address is the ticket it
// touched. Clients re-read the queue on it.
const EventQueueChanged = "queue-changed"

// QueueMode is the queue's mode, as reported in QueueResult.Mode.
type QueueMode string

const (
	QueueModeRunning QueueMode = "running"
	QueueModePaused  QueueMode = "paused"
)
