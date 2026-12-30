package wire

import (
	"time"

	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/server/wire/stopping"
)

// EpicListState is EpicListRow.State. It is a superset of EpicState: it also
// names the epics the Epics page lists that no queue item holds.
type EpicListState string

const (
	// Spelled as literals, not EpicListState(EpicState...): tygo emits a conversion as `any`,
	// which throws when the web app imports the generated file.
	EpicListFinished      EpicListState = "finished"
	EpicListRunning       EpicListState = "running"
	EpicListAwaitingMerge EpicListState = "awaiting-merge"
	EpicListMerging       EpicListState = "merging"
	EpicListPaused        EpicListState = "paused"
	EpicListAwaitingPR    EpicListState = "awaiting-pr"
	EpicListWritingPRText EpicListState = "writing-pr-text"
	EpicListOpeningPR     EpicListState = "opening-pr"
	EpicListFixingCI      EpicListState = "fixing-ci"
	EpicListPROpen        EpicListState = "pr-open"
	// EpicListCIFailing and EpicListPRTextFailed are the Paused epics whose stored
	// land_block_kind is that PR-flow pause.
	EpicListCIFailing    EpicListState = "ci-failing"
	EpicListPRTextFailed EpicListState = "pr-text-failed"

	EpicListReady           EpicListState = "ready"
	EpicListDesigning       EpicListState = "designing"
	EpicListWaitingToDesign EpicListState = "waiting-to-design"
	EpicListQueued          EpicListState = "queued"
	EpicListMergeBlocked    EpicListState = "merge-blocked"
	EpicListDraft           EpicListState = "draft"
	// EpicListNoOpenTickets is an open, unqueued loop epic with no open ticket:
	// nothing to queue, yet not finished.
	EpicListNoOpenTickets EpicListState = "no-open-tickets"
	// EpicListFollowUps is a project's follow-ups card; see followUpsCard.
	EpicListFollowUps EpicListState = "follow-ups"
)

// ProgressStep is the step a flow has reached (Design or Triage); see
// mapProgress. The tickets package owns the per-flow step lists. The constants
// below are literals, not tickets.Step*, because tygo cannot resolve another
// package's constant; TestProgressStepsMatchTickets keeps them in sync.
type ProgressStep string

const (
	ProgressChart          ProgressStep = "chart"
	ProgressResolveTickets ProgressStep = "resolve-tickets"
	ProgressSpec           ProgressStep = "spec"
	ProgressReview         ProgressStep = "review"
	ProgressGrillFindings  ProgressStep = "grill-findings"
	ProgressCreateTickets  ProgressStep = "create-tickets"
	ProgressBranch         ProgressStep = "branch"
	ProgressDone           ProgressStep = "done"
)

// BackLink is the "Milestone N of <Initiative>" data of a Design, its -impl
// epic or an Initiative's chat. All three fields are empty when there is no
// Initiative to link; Milestone alone is zero for a chat with no Milestone.
type BackLink struct {
	Milestone         int    `json:"milestone,omitempty"`
	Initiative        string `json:"initiative,omitempty"`
	InitiativeAddress string `json:"initiative_address,omitempty"`
}

// EpicListRow is one epic of the /v1/epics payload.
type EpicListRow struct {
	Address     string        `json:"address"`
	Project     string        `json:"project"`
	Name        string        `json:"name"`
	Kind        string        `json:"kind"`
	State       EpicListState `json:"state"`
	Done        int           `json:"done"`
	Total       int           `json:"total"`
	CompletedAt time.Time     `json:"completed_at,omitzero"`
	MergedAt    time.Time     `json:"merged_at,omitzero"`
	CreatedAt   time.Time     `json:"created_at,omitzero"`
	// QueuedAt is the epic's first enqueue, else started_at, else merged_at.
	QueuedAt time.Time `json:"queued_at,omitzero"`
	// Queued is set while a queue item holds the epic.
	Queued bool `json:"queued"`
	// Queueable is set when the Queue action applies; see epicQueueable.
	Queueable bool `json:"queueable"`
	// Removed is set for an unmerged epic a Person took off the queue.
	Removed bool `json:"removed,omitempty"`
	// Stopping names the tickets still running on a removed epic; see EpicDetail.
	Stopping []stopping.StoppingTicket `json:"stopping,omitempty"`
	// Blockers are the epics this row waits on; WaitingOnEpic marks a Waiting one, listed as queued or ready.
	Blockers      []EpicBlocker `json:"blockers"`
	WaitingOnEpic bool          `json:"waiting_on_epic,omitempty"`
	// LastActivityAt is the newest claimed_at or done_at of the epic's tickets.
	LastActivityAt time.Time `json:"last_activity_at,omitzero"`
	// MergeBlockKind and MergeBlockReason are set only on a Merge blocked row; see EpicDetail.
	MergeBlockKind   string `json:"land_block_kind,omitempty"`
	MergeBlockReason string `json:"land_block_reason,omitempty"`
	// Map is the map of this epic; see EpicDetail.
	Map *MapRef `json:"map,omitempty"`
	// ProgressStep is set only on a map row.
	ProgressStep ProgressStep `json:"progress_step,omitempty"`
	// QueueSlot is the 1-based slot of the row's loop epic in the queue, 0 when it
	// is not queued. A joined card carries its -impl epic's slot.
	QueueSlot int `json:"queue_slot,omitempty"`
	// PR is set once the epic has a pull request. PRReason is why the last
	// attempt to open or push one could not go on, shown with no pause.
	PR       *PRInfo `json:"pr,omitempty"`
	PRReason string  `json:"pr_reason,omitempty"`

	// The card fields below are set on loop epic rows. A joined card carries both
	// of its epics' addresses in Addresses, the active part first.
	Addresses []string `json:"addresses,omitempty"`
	// Slices are the Slice addresses of a joined Design card, in list order.
	Slices   []string `json:"slices,omitempty"`
	CardKind CardKind `json:"card_kind,omitempty"`
	// Section is where the Epics page puts the card.
	Section     CardSection `json:"section,omitempty"`
	StatusWords string      `json:"status_words,omitempty"`
	// RingProgress is the ring fill in percent, 0 to 100.
	RingProgress int `json:"ring_progress,omitempty"`
	// Working is set by the server when the card's work is running: clients read
	// it instead of matching status words. WorkingWord is the bare word (no
	// "..."), WorkKind picks the arc color.
	Working     bool     `json:"working,omitempty"`
	WorkingWord string   `json:"working_word,omitempty"`
	WorkKind    WorkKind `json:"work_kind,omitempty"`
	// StepLine is the second line of a Follow-ups card in Needs you, such as
	// "2 questions · 1 failed".
	StepLine string `json:"step_line,omitempty"`
	// Reason is the line under the status words when there is something to say.
	Reason  string       `json:"reason,omitempty"`
	Actions []CardAction `json:"actions,omitempty"`
	// Verdict is VerdictConcurrencyCap on a queued epic held by a cap; Reason
	// then names the full caps.
	Verdict string `json:"verdict,omitempty"`
	// LaunchStep is the step of the epic's launching ticket; the card shows it
	// instead of the cap line.
	LaunchStep LaunchStep `json:"launch_step,omitzero"`
	// StatePill and WaitingSince are set on a Needs-you card: the pill word and the
	// start of the wait the section sorts by.
	StatePill    string    `json:"state_pill,omitempty"`
	WaitingSince time.Time `json:"waiting_since,omitzero"`
	// CountdownEndsAt is the deadline of a Design's auto-advance countdown; the client
	// builds "Next run starts in Ns" from it.
	CountdownEndsAt time.Time `json:"countdown_ends_at,omitzero"`
	// TimeKind and TimeStart are the card's time label: what it measures and when it
	// starts. Both are empty when the start is unknown.
	TimeKind  CardTimeKind `json:"time_kind,omitempty"`
	TimeStart time.Time    `json:"time_start,omitzero"`
	// Workspace is the workspace of a Design or epic card; empty on One-off and
	// Follow-ups cards. A joined card reads its Design's.
	Workspace string `json:"workspace,omitempty"`
	// Starred is set on Design and epic cards only.
	Starred bool `json:"starred,omitempty"`
	// HoldRefusal is why Hold would be refused for the queue, on Design and epic cards.
	HoldRefusal string                      `json:"hold_refusal,omitempty"`
	RebaseOffer *rebaseprogress.RebaseOffer `json:"rebase_offer,omitempty"`
	RebaseState string                      `json:"rebase_state,omitempty"`
	// QueuedSlice is the address of the first queued Slice after the current one, on a split Design card.
	QueuedSlice string `json:"queued_slice,omitempty"`
	// BackLink names the Design or Implementation card's Milestone, empty when none resolves.
	BackLink `tstype:",extends"`
	// Workspaces is set on a Follow-ups card only: the workspaces of its project.
	Workspaces []string `json:"workspaces,omitempty"`
	// Unread marks an Implementation card in Needs you or Merged not yet seen; opening the epic clears it.
	Unread bool `json:"unread,omitempty"`
}

// EpicBlocker is an unreleased entry of an epic's blocked_by, ordered invalid
// refs first, then not-moving, then by name; entry 0 is "A". Address, Name and
// State are empty for an Invalid entry, whose Ref is the stored token.
// Deadlocked is separate because a deadlocked epic's State is plain paused.
// Hint is the deepest not-moving epic behind a Waiting blocker, else nil.
type EpicBlocker struct {
	Address    string        `json:"address,omitempty"`
	Name       string        `json:"name,omitempty"`
	State      EpicListState `json:"state,omitempty"`
	Deadlocked bool          `json:"deadlocked,omitempty"`
	Hint       *BlockerHint  `json:"hint,omitempty"`
	Invalid    bool          `json:"invalid,omitempty"`
	Ref        string        `json:"ref,omitempty"`
	// SliceOf is the Design address of a Slice blocker, empty for any other epic.
	SliceOf string `json:"slice_of,omitempty"`
}

// BlockerHint is the epic an EpicBlocker is stuck behind.
type BlockerHint struct {
	Address    string        `json:"address"`
	Name       string        `json:"name"`
	State      EpicListState `json:"state"`
	Deadlocked bool          `json:"deadlocked,omitempty"`
}

// EpicSeenRequest is the body of POST /v1/epics/mark-seen: the card whose
// current state a person has seen.
type EpicSeenRequest struct {
	Address string `json:"address"`
}

// EpicBlockerRequest is the body of POST /v1/epics/blocker: add (or, with
// Remove, drop) one blocker epic on an epic's own blocked_by.
type EpicBlockerRequest struct {
	Address string `json:"address"`
	Blocker string `json:"blocker"`
	Remove  bool   `json:"remove,omitempty"`
	// ByGx marks a blocker gx adds or removes for a Ready epic; never sent by a client.
	ByGx bool `json:"-"`
	// NoRescan leaves the rescan to the caller, which holds a lock the rescan needs; never sent by a client.
	NoRescan bool `json:"-"`
}

// EpicBlockerResult is the answer to POST /v1/epics/blocker. BlockedBy is the
// epic's stored blocked_by after the write, or unchanged on a refusal. A
// refusal writes nothing and carries a stable Reason; a cycle also names the
// Blocker (bare epic name) and the wait Chain.
type EpicBlockerResult struct {
	BlockedBy []string `json:"blocked_by"`
	Refused   bool     `json:"refused,omitempty"`
	Reason    string   `json:"reason,omitempty"`
	Message   string   `json:"message,omitempty"`
	Blocker   string   `json:"blocker,omitempty"`
	Chain     []string `json:"chain,omitempty"`
}

// FollowUpCount is one project's follow-ups epic as the sidebar badge and popover
// show it. Bugs, Ideas and Other (no category) sum to Open.
type FollowUpCount struct {
	Project string `json:"project"`
	Open    int    `json:"open"`
	Bugs    int    `json:"bugs"`
	Ideas   int    `json:"ideas"`
	Other   int    `json:"other"`
	// Workspaces are the workspaces of the project's Design and Implementation
	// cards, or just the Default workspace when it has none.
	Workspaces []string `json:"workspaces,omitempty"`
}

// EpicList is the /v1/epics payload.
type EpicList struct {
	Epics []EpicListRow `json:"epics"`
	// Projects is every project, including those with no epics: the project
	// pickers list them all.
	Projects []string `json:"projects,omitempty"`
	// FollowUps lists the projects with an open follow-up.
	FollowUps []FollowUpCount `json:"follow_ups"`
	// RecentlyFinished is config server.recently-finished: how many Finished cards
	// the page shows before a filter.
	RecentlyFinished int `json:"recently_finished,omitempty"`
}

// CardSection is the Epics page section a card belongs to. The server decides it;
// the web client does not derive sections.
type CardSection string

// Spelled as literals for tygo; see the comment on EpicListState.
const (
	SectionNeedsYou      CardSection = "needs-you"
	SectionImplementing  CardSection = "implementing"
	SectionDesigning     CardSection = "designing"
	SectionReadyToQueue  CardSection = "ready-to-queue"
	SectionReadyToDesign CardSection = "ready-to-design"
	SectionFinished      CardSection = "finished"
	// SectionOnHold holds every held card, after Finished.
	SectionOnHold CardSection = "on-hold"
)

// CardKind is the kind of an Epics page card.
type CardKind string

const (
	CardKindImplementation CardKind = "implementation"
	CardKindDesign         CardKind = "design"
	CardKindOneOff         CardKind = "one-off"
	CardKindFollowUps      CardKind = "follow-ups"
)

// WorkKind is the kind of work a working card shows.
type WorkKind string

const (
	WorkKindDesign         WorkKind = "design"
	WorkKindImplementation WorkKind = "implementation"
)

// CardActionKind names what a card button does.
type CardActionKind string

const (
	CardActionQueue      CardActionKind = "queue"
	CardActionAnswer     CardActionKind = "answer"
	CardActionOpenTicket CardActionKind = "open-ticket"
	CardActionOpenEpic   CardActionKind = "open-epic"
	CardActionMerge      CardActionKind = "merge"
	// StashMerge targets the epic like Merge; its route is a later ticket's.
	CardActionStashMerge CardActionKind = "stash-merge"
	// Design actions target its epic. Design and Continue start a session, Answer and Open navigate.
	CardActionDesign   CardActionKind = "design"
	CardActionContinue CardActionKind = "continue"
	CardActionOpen     CardActionKind = "open"
	// Unhold targets the card's active address.
	CardActionUnhold CardActionKind = "unhold"
	// The PR actions target the epic. Open on GitHub is a link: its Link is the PR's URL.
	CardActionCreatePR       CardActionKind = "create-pr"
	CardActionAttachPR       CardActionKind = "attach-pr"
	CardActionTryAgain       CardActionKind = "try-again"
	CardActionMarkMerged     CardActionKind = "mark-merged"
	CardActionOpenPR         CardActionKind = "open-pr"
	CardActionRebaseTryAgain CardActionKind = "rebase-try-again"
	CardActionRebaseResume   CardActionKind = "rebase-resume-without"
)

// PRState is PRInfo.State.
type PRState string

// Spelled as literals for tygo; see the comment on EpicListState.
const (
	PRDraft  PRState = "draft"
	PRReady  PRState = "ready"
	PRMerged PRState = "merged"
)

// PRInfo is an epic's pull request as both pages show it. It is live and never
// stored; after a restart only Number, URL and Chip are set until the first poll.
type PRInfo struct {
	Number int     `json:"number"`
	URL    string  `json:"url,omitempty"`
	State  PRState `json:"state,omitempty"`
	// Checks is the check summary: "2 of 5 checks running", "go-test failed".
	Checks string `json:"checks,omitempty"`
	// Chip is the card's chip text: "#412 · draft".
	Chip string `json:"chip"`
	// Unreachable is set while GitHub does not answer.
	Unreachable bool `json:"unreachable,omitempty"`
}

// CardAction is one button of a card. Target is the address the button opens (a
// ticket for Answer and Open ticket, an epic for Open epic) or acts on (Merge).
type CardAction struct {
	Kind   CardActionKind `json:"kind"`
	Label  string         `json:"label"`
	Target string         `json:"target,omitempty"`
	// Link is the server's hash route for the button; without it the client opens the ticket page.
	Link string `json:"link,omitempty"`
}

// CardTimeKind says what the card's start time measures; the client words it.
type CardTimeKind string

// Spelled as literals for tygo; see the comment on EpicListState.
const (
	CardTimeElapsed  CardTimeKind = "elapsed"
	CardTimeWaiting  CardTimeKind = "waiting"
	CardTimeCreated  CardTimeKind = "created"
	CardTimeFinished CardTimeKind = "finished"
)

// EpicState is EpicSummary.State.
type EpicState string

const (
	EpicStateAwaitingMerge EpicState = "awaiting-merge"
	EpicStateFinished      EpicState = "finished"
	EpicStateRunning       EpicState = "running"
	// EpicStateMerging is an epic whose only unfinished tickets are merge tickets
	// that are open or claimed.
	EpicStateMerging EpicState = "merging"
	// EpicStateWaiting is Waiting for a slot: runnable, not yet running.
	EpicStateWaiting EpicState = "waiting"
	// EpicStateWaitingOnEpic is Waiting on epic: the epic's own blocked_by names
	// an unreleased epic. It takes no slot and is not paused.
	EpicStateWaitingOnEpic EpicState = "waiting-on-epic"
	// The PR flow's states, derived from the ticket store. Writing PR text,
	// Opening PR (the text is done) and Fixing CI are Merging's siblings; PR open
	// has a pull request and no merge.
	EpicStateAwaitingPR    EpicState = "awaiting-pr"
	EpicStateWritingPRText EpicState = "writing-pr-text"
	EpicStateOpeningPR     EpicState = "opening-pr"
	EpicStateFixingCI      EpicState = "fixing-ci"
	EpicStatePROpen        EpicState = "pr-open"
	// EpicStatePaused is an epic with nothing runnable: a paused ticket, a
	// dependency deadlock, or a blocked merge. EpicSummary.Reason says which.
	EpicStatePaused EpicState = "paused"
)

// The reasons a Paused epic gives for itself, when no ticket is paused.
const (
	EpicReasonDeadlock     = "Dependency deadlock"
	EpicReasonMergeBlocked = "Merge blocked"
	EpicReasonCIFailing    = "CI failing"
	EpicReasonPRTextFailed = "PR text failed"
)

// SummaryTicket is one ticket in an EpicSummary: an active one carries
// ClaimedAt, a Paused one carries Recovery and its unclipped Pause reason.
type SummaryTicket struct {
	Address   string    `json:"address"`
	Title     string    `json:"title"`
	Status    string    `json:"status"`
	ClaimedAt time.Time `json:"claimed_at,omitzero"`
	// LaunchStep is set while an active ticket's launch runs.
	LaunchStep LaunchStep `json:"launch_step,omitzero"`
	Recovery   string     `json:"recovery,omitempty"`
	Reason     string     `json:"reason,omitempty"`
	// ReasonLabel is the plain-words label of the ticket's pause reason.
	ReasonLabel string `json:"reason_label,omitempty"`
	// Summary is the open question's summary line, or the pause reason without one.
	Summary string `json:"summary,omitempty"`
	// Answerable is set when a person's reply can go to the open question.
	Answerable bool `json:"answerable"`
	// Answered is set on an open ticket whose latest question has an answer.
	Answered bool `json:"answered"`
	// NeedsApproval is set on an active ticket whose agent waits on a permission prompt.
	NeedsApproval bool `json:"needs_approval"`
}

// EpicSummary is one epic holding a queue item, as the web page's cards show it.
type EpicSummary struct {
	Address string    `json:"address"`
	Name    string    `json:"name"`
	Project string    `json:"project"`
	State   EpicState `json:"state"`
	Done    int       `json:"done"`
	Total   int       `json:"total"`
	// Active is the running tickets, listed only while the epic is Running.
	Active []SummaryTicket `json:"active"`
	Paused []SummaryTicket `json:"parked"`
	// Blockers are the epics this one waits on, as in EpicListRow.Blockers.
	Blockers    []EpicBlocker               `json:"blockers,omitempty"`
	RebaseOffer *rebaseprogress.RebaseOffer `json:"rebase_offer,omitempty"`
	// RebaseStatus is the status line of a running or failed rebase onto main.
	RebaseStatus string `json:"rebase_status,omitempty"`
	// HasRepair is set when a paused ticket is broken (stuck or error), so
	// both clients show a fault in the alarm color instead of a question.
	HasRepair bool `json:"has_repair"`
	// Reason is why a Paused epic is paused: the reason of its first paused
	// ticket, else "Dependency deadlock" or "Merge blocked". It is empty for a
	// Paused epic that holds only drafts.
	Reason string `json:"reason,omitempty"`
	// Verdict and VerdictReason are the next ready ticket's cap verdict while a
	// cap holds the epic: VerdictConcurrencyCap and the full caps.
	Verdict       string `json:"verdict,omitempty"`
	VerdictReason string `json:"verdict_reason,omitempty"`
	// More is the number of paused tickets beyond the first, whose reason Reason shows.
	More int `json:"more,omitempty"`
	// Detail is the cycle that deadlocks the epic, or why its merge is blocked.
	Detail string `json:"detail,omitempty"`
	// MergeBlocked is set on a Paused epic whose last merge failed, so clients
	// keep offering the merge action.
	MergeBlocked bool `json:"merge_blocked,omitempty"`
	// MergeBlockKind is the pause reason of a blocked merge.
	MergeBlockKind string `json:"merge_block_kind,omitempty"`
	// Actions are the verbs of a blocked merge's pause, from the pause-to-verb table.
	Actions []string `json:"actions,omitempty"`
	// Stopping names the tickets still running on a removed epic; see EpicDetail.
	Stopping []stopping.StoppingTicket `json:"stopping,omitempty"`
}
