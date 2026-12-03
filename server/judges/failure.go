package judges

import (
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// cancelledReason is why a follow-up with a cancelled judge failed.
const cancelledReason = "cancelled"

// Failure reports whether the follow-up with currentJudge failed, and why. The
// follow-up stores no failure: its current judge ticket is the only record.
func (f *FollowUps) Failure(currentJudge string) (reason string, failed bool, err error) {
	if currentJudge == "" {
		return "", false, nil
	}
	judge, err := tickets.ParseAddress(currentJudge, tickets.AddressContext{})
	if err != nil {
		return "", false, err
	}
	loc, err := locate(f.d.Projects, judge)
	if err != nil {
		return "", false, err
	}
	switch t := loc.Ticket; t.RawStatus() {
	case tickets.StatusCancelled:
		return cancelledReason, true, nil
	case tickets.StatusPausedRepair:
		if t.PauseReason == schema.PauseRetryExhausted {
			return ticketlog.PauseDetail(loc.Epic, t), true, nil
		}
	}
	return "", false, nil
}
