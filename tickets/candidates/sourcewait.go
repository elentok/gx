package candidates

import "github.com/elentok/gx/tickets"

// BlocksSourced reports whether e, a source epic of a follow-up, holds code
// that is not on trunk, so the follow-up waits for it. A project without git
// has no trunk. Archived and cancelled epics, the one-offs and follow-ups
// epics, and maps, backlogs and initiatives never block. An epic with nothing
// to merge is stamped merged when it finishes, so it does not block either.
func BlocksSourced(e tickets.Epic, noGit bool) bool {
	switch {
	case noGit, !e.HoldsLoopWork(), !e.ArchivedAt.IsZero(), e.Status == "cancelled":
		return false
	case e.Name == tickets.FollowUpsEpic, e.Name == tickets.OneOffsEpic:
		return false
	}
	return e.MergedAt.IsZero()
}
