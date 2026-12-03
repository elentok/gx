package candidates

import "github.com/elentok/gx/tickets"

// BlocksSourced reports whether e, a source epic of a follow-up, holds code
// that is not on trunk, so the follow-up waits for it. Archived and cancelled
// epics, the follow-ups epic, and maps, backlogs and initiatives never block;
// nor does an epic with no code to land (holdsUnlandedCode). An epic with
// nothing to merge is stamped merged when it finishes, so it does not block
// either.
func BlocksSourced(e tickets.Epic, noGit bool) bool {
	switch {
	case !e.HoldsLoopWork(), !e.ArchivedAt.IsZero(), e.Status == "cancelled":
		return false
	case e.Name == tickets.FollowUpsEpic:
		return false
	}
	return holdsUnlandedCode(e, noGit)
}
