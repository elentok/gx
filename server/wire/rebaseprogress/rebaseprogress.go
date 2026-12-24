// Package rebaseprogress holds the wire types of the rebase onto main.
package rebaseprogress

// RebaseOffer is the "Rebase on main" action of an epic. Absent means not
// offered; an empty Reason means offered; a Reason greys the action.
type RebaseOffer struct {
	Reason string `json:"reason,omitempty"`
}

// RebasePreview is what the "Rebase on main" confirm shows.
type RebasePreview struct {
	// Tickets are the ones whose branches the rebase moves.
	Tickets []RebaseTicket `json:"tickets,omitempty"`
	// Agents are the running agents the rebase stops whose tickets have no
	// branch that moves, such as a ci-fix agent in the feature worktree.
	Agents []RebaseAgent `json:"agents,omitempty"`
	// RemoteBranch is set when origin holds the epic branch, so the push that
	// follows is a force push.
	RemoteBranch bool `json:"remote_branch,omitempty"`
	// PRURL is the epic's pull request, which the force push updates.
	PRURL string `json:"pr_url,omitempty"`
}

// RebaseAgent is one running agent of a RebasePreview with no moving branch.
type RebaseAgent struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// RebaseTicket is one ticket of a RebasePreview.
type RebaseTicket struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Running bool   `json:"running,omitempty"`
}

// RebaseProgress is what the steps panel reads while a rebase onto main runs.
type RebaseProgress struct {
	Step          string `json:"step"`
	TicketsDone   int    `json:"tickets_done"`
	TicketsTotal  int    `json:"tickets_total"`
	ConflictAgent string `json:"conflict_agent,omitempty"`
	// Abandoned is set once the Person chose Resume without rebasing; no step
	// runs then. The next rebase replaces the record.
	Abandoned bool `json:"abandoned,omitempty"`
	// WaitingForMerge is set while the rebase waits for a ticket merge that
	// holds the merge lock.
	WaitingForMerge bool `json:"waiting_for_merge,omitempty"`
	// Branches are the ids of the tickets whose branches the rebase moves.
	Branches []string `json:"branches,omitempty"`
	// CurrentTicket is the id of the ticket being rebased.
	CurrentTicket string `json:"current_ticket,omitempty"`
	// Rebased are the ids of the tickets rebased so far.
	Rebased []string `json:"rebased,omitempty"`
}
