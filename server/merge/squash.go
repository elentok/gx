package merge

import (
	"slices"

	"github.com/elentok/gx/git"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
)

// squashEpic squashes the epic's branch before the server moves target to it
// (ADR 0055). An epic with a pull request keeps its commits. epics must come
// from tickets.LoadResolved, which sets the names a squash saves tips under.
func squashEpic(repo git.Repo, epics []tickets.Epic, name, target string) error {
	var epic *tickets.Epic
	if i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == name }); i >= 0 {
		epic = &epics[i]
		// Read again: a pull request may be stamped after epics were loaded.
		if tickets.LoadEpicAt(epic.Path).PRNumber != 0 {
			return nil
		}
	}
	return rlmerge.SquashEpicBranch(repo, target, name, epic)
}
