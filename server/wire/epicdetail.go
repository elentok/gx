package wire

import (
	"time"

	"github.com/elentok/gx/server/wire/diffwire"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/server/wire/stopping"
	"github.com/elentok/gx/server/wire/ticketwriting"
)

// Epic kinds of an EpicDetail.
const (
	EpicKindLoop = "loop"
	EpicKindMap  = "map"
)

// MapRef names the map a view pairs with. An archived map can share its address
// with a live one, so Archived says which of the two it is.
type MapRef struct {
	Address  string `json:"address"`
	Archived bool   `json:"archived"`
}

// MapSection is one "## Heading" block of a map's body, its markdown as written.
type MapSection struct {
	Heading  string `json:"heading"`
	Markdown string `json:"markdown"`
}

// EpicDetailRow is one ticket of an EpicDetail. A map epic's rows leave Parent,
// Cost, Asking, Question and Reason empty.
type EpicDetailRow struct {
	Address        string `json:"address"`
	Title          string `json:"title"`
	RenderedStatus string `json:"rendered_status"`
	Type           string `json:"type,omitempty"`
	Parent         string `json:"parent,omitempty"`
	// LongTicketTurns and LongTicketThreshold feed the Long-running badge; both are 0 when unmarked.
	LongTicketTurns     int `json:"long_ticket_turns,omitempty"`
	LongTicketThreshold int `json:"long_ticket_threshold,omitempty"`
	// Elapsed (seconds) is set on merge, running rows tick from ClaimedAt; on a map row it is done minus claim.
	Elapsed int     `json:"elapsed,omitempty"`
	Cost    float64 `json:"cost,omitempty"`
	// HadCodex marks a ticket with a Codex session; its Cost covers only the Claude part.
	HadCodex   bool       `json:"had_codex,omitempty"`
	ClaimedAt  time.Time  `json:"claimed_at,omitzero"`
	LaunchStep LaunchStep `json:"launch_step,omitzero"`
	// HolderUnreachable is set while gx retries a holder that is alive but did not answer.
	HolderUnreachable bool `json:"holder_unreachable,omitempty"`
	// Blockers are own-epic ticket numbers ("04"): the unresolved ones, or a waiting fork's parent.
	Blockers []string `json:"blockers,omitempty"`
	// Asking is set on a paused ticket with an open question; Question is its summary line.
	Asking   bool   `json:"needs_answer,omitempty"`
	Question string `json:"question,omitempty"`
	// Reason is a paused loop-epic ticket's plain-words pause reason; ReviewLink a mock review's page.
	Reason     string `json:"reason,omitempty"`
	ReviewLink string `json:"review_link,omitempty"`
	// State is the token the fix-agent route needs; set on a row paused for repair.
	State string `json:"state,omitempty"`
	// FixPrompt is the prompt the fix agent starts from; set on a row paused for repair.
	FixPrompt string `json:"fix_prompt,omitempty"`
	// Current and Blocked are set on a map epic's rows: Current is the claimed
	// ticket, else the frontier one; Blocked is an open ticket with unresolved blockers.
	Current     bool   `json:"current,omitempty"`
	Blocked     bool   `json:"blocked,omitempty"`
	RebaseLabel string `json:"rebase_label,omitempty"` // where the rebase onto main left it
	// FollowUps are the follow-ups a Ready epic's ticket was made from.
	FollowUps []EpicFollowUp `json:"follow_ups,omitempty"`
	// HarnessLabel is set on a loop epic's open, blocked and claimed rows.
	HarnessLabel `tstype:",extends"`
}

// EpicFollowUp is one follow-up of a Ready epic's ticket. Decisions are the
// choices the Judge made alone, without the "(decided by agent)" mark.
type EpicFollowUp struct {
	Address   string   `json:"address"`
	Number    string   `json:"number"`
	Title     string   `json:"title"`
	Decisions []string `json:"decisions,omitempty"`
}

// MapStepState is where a Progress step stands.
type MapStepState string

const (
	MapStepDone    MapStepState = "done"
	MapStepCurrent MapStepState = "current"
	MapStepTodo    MapStepState = "todo"
)

// MapStep is one of the eight Progress steps of a map epic.
type MapStep struct {
	Step  ProgressStep `json:"step"`
	Label string       `json:"label"`
	State MapStepState `json:"state"`
}

// EpicStats is an epic page's Stats section. Every field is absent when it is
// not stamped, never zero by default.
type EpicStats struct {
	LinesAdded   *int   `json:"lines_added,omitempty"`
	LinesRemoved *int   `json:"lines_removed,omitempty"`
	TotalTokens  *int64 `json:"total_tokens,omitempty"`
	// Cost is absent when any ticket had a Codex session.
	Cost *float64 `json:"cost,omitempty"`
	// LeadTime is in seconds, from created_at to the merge (loop) or completion
	// (map); LeadTimeSoFar is set while that end is unset and LeadTime runs to now.
	LeadTime      *int `json:"lead_time,omitempty"`
	LeadTimeSoFar bool `json:"lead_time_so_far,omitempty"`
	// Friction is a loop epic's summed friction values.
	Friction *EpicFriction `json:"friction,omitempty"`
}

// EpicFriction is the Friction part of EpicStats.
type EpicFriction struct {
	// PausesByReason counts pauses by reason, so the client can show the top ones.
	PausesByReason map[string]int `json:"pauses_by_reason,omitempty"`
	RunEvents      map[string]int `json:"run_events,omitempty"`
	PausedSecs     int            `json:"paused_secs"`
	// WebShare is the fraction of pause endings made on the web; absent with no endings.
	WebShare *float64 `json:"web_share,omitempty"`
}

// EpicDetail is the /v1/epics/detail payload. Seconds and dollars throughout;
// the payload carries no token counts outside Stats.
type EpicDetail struct {
	Address string `json:"address"`
	Kind    string `json:"kind"`
	// State is empty for a map epic.
	State   EpicState `json:"state,omitempty"`
	Summary string    `json:"summary"`
	// Done counts cancelled tickets too.
	Done  int `json:"done"`
	Total int `json:"total"`
	// WallClock runs from the epic's started_at to completed_at, or to now while
	// it runs; it is absent before the first claim. AgentTime and CostTotal add up
	// merged tickets only and are always sent, so a zero total still shows.
	WallClock int             `json:"wall_clock,omitempty"`
	AgentTime int             `json:"agent_time"`
	CostTotal float64         `json:"cost_total"`
	Rows      []EpicDetailRow `json:"rows"`
	// ArchivedAt is set on an archived epic's detail only; it is absent for an active one.
	ArchivedAt time.Time `json:"archived_at,omitzero"`
	// HasCommitsAhead is set for an unmerged loop epic whose branch has a commit
	// past its derived base.
	HasCommitsAhead bool `json:"has_commits_ahead,omitempty"`
	// ViewDiff: DiffBase and DiffTip are base and branch for an unmerged epic,
	// the stamped SHAs for a merged one (both empty when no range was recorded).
	diffwire.ViewDiff `tstype:",extends"`
	// Queueable is set when the Queue action applies; see epicQueueable.
	Queueable bool `json:"queueable"`
	// Removed is set for an unmerged epic a Person took off the queue.
	Removed bool `json:"removed,omitempty"`
	// Stopping names the tickets still running on a removed epic, in ticket order; empty unless stopping.
	Stopping       []stopping.StoppingTicket      `json:"stopping,omitempty"`
	Rebase         *rebaseprogress.RebaseProgress `json:"rebase,omitempty"`           // nil unless a rebase onto main runs
	OldBaseTickets []string                       `json:"old_base_tickets,omitempty"` // tickets a rebase left on the old base
	RebasePanel    *rebaseprogress.RebasePanel    `json:"rebase_panel,omitempty"`
	Queued         bool                           `json:"queued"` // holds a queue item; a Waiting epic not queued waits for no slot
	// FollowUpActions is set on a Ready epic that is open and was never queued:
	// only then do Close and Move apply to its follow-ups.
	FollowUpActions bool   `json:"follow_up_actions,omitempty"`
	Reason          string `json:"reason,omitempty"` // the rebase-on-main reason
	// MergeBlockKind and MergeBlockReason: why a Merge blocked epic's last merge paused.
	MergeBlockKind   string `json:"land_block_kind,omitempty"`
	MergeBlockReason string `json:"land_block_reason,omitempty"`
	// MergeBlockFiles is every file a dirty-trunk pause names; the reason caps its list.
	MergeBlockFiles []string `json:"land_block_files,omitempty"`
	// Actions are a Merge blocked epic's pause verbs (pause-to-verb table), in display order.
	Actions []string `json:"actions,omitempty"`
	// ActionInfo gives each entry of Actions its button label and tooltip.
	ActionInfo map[string]ActionInfo `json:"action_info,omitempty"`
	// Steps is a map epic's Progress, and Slices its Slice list in order. A Design
	// with no Slice yet sends none.
	Steps                     []MapStep             `json:"steps,omitempty"`
	Slices                    []epicslice.EpicSlice `json:"slices,omitempty"`
	epicslice.SliceMembership `tstype:",extends"`
	// Sections are a map epic's non-empty sections, in file order.
	Sections []MapSection `json:"sections,omitempty"`
	// Map is the map of this epic, absent when there is none.
	Map *MapRef `json:"map,omitempty"`
	// Retro is the epic's own Retro, absent when there is none.
	Retro *epicslice.Retro `json:"retro,omitempty"`
	// Blockers are the epics this one waits on, as in EpicListRow.Blockers.
	Blockers    []EpicBlocker               `json:"blockers,omitempty"`
	RebaseOffer *rebaseprogress.RebaseOffer `json:"rebase_offer,omitempty"`
	// BackLink names the Milestone a Design or its -impl epic belongs to.
	BackLink `tstype:",extends"`
	// RingProgress is a map epic's Design progress in percent, as on the Design card.
	RingProgress int `json:"ring_progress,omitempty"`
	// DesignSection is a map's own card section, read for the page tone even when the card shows -impl.
	DesignSection CardSection `json:"design_section,omitempty"`
	// Working is set while the epic works, by the same rule as the card: a map while its Design works, a loop in a state with a working word.
	Working bool `json:"working,omitempty"`
	// StatusWords is the card's status line; PR, PRReason, PRActions, PRNotice and
	// PRActivity are the PR flow's live info, failure reason, buttons, the red
	// notice's text (a pause or a failed open) and the activity list, newest first.
	StatusWords string            `json:"status_words,omitempty"`
	PR          *PRInfo           `json:"pr,omitempty"`
	PRReason    string            `json:"pr_reason,omitempty"`
	PRActions   []CardAction      `json:"pr_actions,omitempty"`
	PRNotice    string            `json:"pr_notice,omitempty"`
	PRActivity  []PRActivityEntry `json:"pr_activity,omitempty"`
	// Draft is set on a loop epic that is still being published into.
	Draft bool `json:"draft,omitempty"`
	// NamesInitiative says the address names an Initiative and no promote of it
	// is still running. PromoteSession is the session such a promote started,
	// kept until the server restarts.
	NamesInitiative bool   `json:"names_initiative,omitempty"`
	PromoteSession  string `json:"promote_session,omitempty"`
	// PromoteError is why the last promote left the Design in place, kept until
	// the server restarts, the Design is deleted or a promote of it succeeds.
	PromoteError string `json:"promote_error,omitempty"`
	// Deletable is set on an uncharted design, the rule the designs delete route guards.
	Deletable bool      `json:"deletable,omitempty"`
	Stats     EpicStats `json:"stats"`
	// TicketWriting is a map epic's, absent while it has no drafts manifest.
	TicketWriting *ticketwriting.TicketWriting `json:"ticket_writing,omitempty"`
}

// PRActivityKind sets the dot colour of a PR activity entry.
type PRActivityKind string

// Spelled as literals for tygo; see the comment on EpicListState.
const (
	PRActivityInfo    PRActivityKind = "info"
	PRActivityGood    PRActivityKind = "good"
	PRActivityWarning PRActivityKind = "warning"
	PRActivityBad     PRActivityKind = "bad"
)

// PRActivityEntry is one line of an epic's PR activity list.
type PRActivityEntry struct {
	Time   time.Time      `json:"time"`
	Kind   PRActivityKind `json:"kind"`
	Text   string         `json:"text"`
	Detail string         `json:"detail,omitempty"`
	// Ticket is the address of the ticket the entry was read from, when it was.
	Ticket string `json:"ticket,omitempty"`
}
