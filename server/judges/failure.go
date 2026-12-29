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
// epics are the judge's project as the caller loaded it: the list asks once per
// follow-up, so a load here would read the whole project once per row.
func (f *FollowUps) Failure(currentJudge string, epics []tickets.Epic) (reason string, failed bool, err error) {
	if currentJudge == "" {
		return "", false, nil
	}
	loc, err := f.locateJudge(currentJudge, epics)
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

// locateJudge finds the judge ticket at currentJudge in its project's loaded epics.
func (f *FollowUps) locateJudge(currentJudge string, epics []tickets.Epic) (tickets.Location, error) {
	judge, err := tickets.ParseAddress(currentJudge, tickets.AddressContext{})
	if err != nil {
		return tickets.Location{}, err
	}
	dir, err := f.d.Projects.Dir(judge.Project)
	if err != nil {
		return tickets.Location{}, err
	}
	return tickets.Locate(judge.Project, dir, epics, judge)
}
