package judges

import (
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// PhaseKind says where a follow-up stands with its judge.
type PhaseKind int

const (
	// PhaseClosed is a follow-up that is no longer open: claimed or decided.
	PhaseClosed PhaseKind = iota
	PhaseAsking
	PhaseWaiting
	PhaseJudging
	PhaseFailed
)

// Phase is the standing of one follow-up.
type Phase struct {
	Kind PhaseKind
	// Reason is why a failed follow-up failed.
	Reason string
	// Judge is the current judge of a waiting, judging or failed follow-up, zero
	// when there is none or it cannot be found.
	Judge tickets.Ticket
}

// Phase is the one place that splits the tickets of the follow-ups epic, for the
// page's groups and for what the Person may change. epics are the follow-up's
// project as the caller loaded it.
func (f *FollowUps) Phase(tk schema.Ticket, epics []tickets.Epic) Phase {
	switch {
	case tk.Status != schema.StatusDraft && tk.Status != schema.StatusOpen:
		return Phase{Kind: PhaseClosed}
	case tk.CurrentJudge != "" && tk.JudgeState == schema.JudgeStateAsking && tk.JudgeResult == schema.JudgeResultQuestion:
		return Phase{Kind: PhaseAsking}
	case tk.JudgeResult != "":
		return Phase{Kind: PhaseClosed}
	case tk.CurrentJudge == "":
		return Phase{Kind: PhaseWaiting}
	}
	// A judge that cannot be read stays zero and counts as judging.
	loc, _ := f.locateJudge(tk.CurrentJudge, epics)
	p := Phase{Kind: PhaseJudging, Judge: loc.Ticket}
	if reason, failed, err := f.Failure(tk.CurrentJudge, epics); err == nil && failed {
		p.Kind, p.Reason = PhaseFailed, reason
		return p
	}
	// The scan writes current_judge when it creates the judge, before the judge
	// limit lets it be claimed, so an unclaimed judge is queued.
	if s := schema.Status(loc.Ticket.Status); s == schema.StatusOpen || s == schema.StatusDraft {
		p.Kind = PhaseWaiting
	}
	return p
}
