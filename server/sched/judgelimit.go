package sched

import (
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/tickets/schema"
)

// judgeRunLimit is how long one agent session of a Judge may run. A Judge gets
// no stall nudge, so nothing else ends one that hangs mid-turn.
const judgeRunLimit = 30 * time.Minute

var overdueJudgeStop = runs.Stop{
	Kind:        events.IterationError,
	Reason:      "the judge ran for more than 30 minutes without ending",
	CloseReason: ticketops.CloseOverdue,
}

// StopOverdueJudges stops each Judge that is past judgeRunLimit as of now; the
// run's own settle then counts the failed attempt. It runs one pass; tests call
// it directly.
func (s *Scheduler) StopOverdueJudges(now time.Time) {
	for _, t := range s.Registry.List() {
		if !judgeOverdue(t, now) {
			continue
		}
		ticket, err := schema.ParseTicket(t.TicketPath)
		if err != nil || ticket.Status != schema.StatusClaimed {
			continue
		}
		if err := s.Budget.Stopper().StopOverdue(t, overdueJudgeStop); err != nil {
			s.Log.Warn("stop overdue judge", "ticket", t.Address, "err", err)
		}
	}
}

// judgeOverdue reports whether t is a Judge working past its limit. A rate
// limit is a wait: the clock is off while a hold waits to send "continue" and
// starts again once it stops. RateLimited alone stays set after that.
func judgeOverdue(t runs.TrackedRun, now time.Time) bool {
	if !t.Judge || t.State == runs.Launching || t.Watched || !t.WaitingSince.IsZero() || t.HolderUnreachable || t.Settling {
		return false
	}
	if t.RateLimited && t.RateLimitResumedAt.IsZero() {
		return false
	}
	start := t.LaunchedAt
	if start.IsZero() {
		start = t.StartedAt
	}
	if t.RateLimitResumedAt.After(start) {
		start = t.RateLimitResumedAt
	}
	return now.Sub(start) >= judgeRunLimit
}
