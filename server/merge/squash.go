package merge

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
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
	if err := squashEpic(info.Repo, epics, o.Epic, target); err != nil {
		return err
	}
	// A merge ticket a person added names no starting point yet. A pull
	// request epic's is not squashed and gets none.
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == o.Epic })
	if i < 0 || tickets.LoadEpicAt(epics[i].Path).PRNumber != 0 {
		return nil
	}
	point, err := startingPoint(info.Repo.Root, epics[i])
	if err != nil || point == "" {
		return err
	}
	return schema.UpdateTicketWithBody(o.Ticket.Path, func(_ *schema.Ticket, body *string) {
		if !strings.Contains(*body, "\n"+startingPointKey) {
			*body += startingPointNote(target, point)
		}
	})
}

const startingPointKey = "Starting point: "

// startingPoint is e's rlmerge.StartingPoint above the project's trunk, "" when
// its branch is not stacked or not local.
func startingPoint(repo string, e tickets.Epic) (string, error) {
	if !git.RefExists(repo, "refs/heads/"+e.Name) {
		return "", nil
	}
	trunk, err := ticketgit.Trunk(filepath.Dir(e.Path), repo)
	if err != nil {
		return "", err
	}
	return rlmerge.StartingPoint(repo, trunk, e.Name, rlmerge.EpicNames(e))
}

// startingPointNote is what a local merge ticket of a stacked epic says; the
// gx-merge skill reads its first line.
func startingPointNote(target, point string) string {
	return fmt.Sprintf("\n%[1]s%[3]s\n\nThe branch is stacked. While `git merge-base --is-ancestor %[3]s HEAD` exits 0, rebase with `git rebase --onto %[2]s %[3]s`; otherwise use `git rebase %[2]s`.\n",
		startingPointKey, target, point)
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
