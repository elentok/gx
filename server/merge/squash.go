package merge

import (
	"fmt"
	"slices"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
)

// squashForAgent squashes the epic's branch before a merge ticket's agent
// starts, so it resolves conflicts once. dir is the feature worktree. A rebase
// in progress there (a relaunched ticket) leaves the branch alone: moving it
// makes `git rebase --continue` fail at its end.
func squashForAgent(project string, o ralphloop.OneIteration, dir string, mergeTarget func() (string, error)) error {
	busy, err := history.RebaseInProgress(dir)
	if err != nil || busy {
		return err
	}
	target, err := mergeTarget()
	if err != nil {
		return fmt.Errorf("resolving merge target: %w", err)
	}
	info, err := git.IdentifyDir(o.RepoDir)
	if err != nil {
		return err
	}
	epics, err := tickets.LoadResolved(project, o.ScratchDir)
	if err != nil {
		return err
	}
	return squashEpic(info.Repo, epics, o.Epic, target)
}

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
