// Package rebaseprogress is the wire type of a running rebase onto main.
package rebaseprogress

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
}
