// Package rebaserestore puts the branches of a failed or interrupted rebase onto
// main back where the rebase marker found them.
package rebaserestore

import (
	"errors"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/merge/rebasepanel"
)

// Branches aborts a half-done rebase in each worktree the marker names, then puts
// every branch back. Best effort per branch: one failure must not leave the
// others half rebased. It returns each branch it could not put back with the
// commit it should be at, and records them in the epic's run log in pdir: the
// marker is cleared after, so the log is then the only record of those commits.
func Branches(log *slog.Logger, pdir, wtDir, epic, repo string, m rlmerge.RebaseMarker) (lost []string) {
	restore := func(wt, branch, tip string) {
		err := restoreBranch(repo, wt, branch, tip)
		if err == nil {
			return
		}
		log.Warn("restore branch", "branch", branch, "tip", tip, "err", err)
		entry := branch + " should be at " + tip
		lost = append(lost, entry)
		ev := runlog.Event{Type: string(events.RebaseStep), Reason: rebasepanel.NotRestored + entry}
		if err := runlog.AppendEvent(pdir, epic, ev); err != nil {
			log.Warn("log unrestored branch", "branch", branch, "err", err)
		}
	}
	feature := filepath.Join(wtDir, epic)
	dirs := []string{feature}
	for id := range m.TicketTips {
		_, _, wt := worktree.IterationIdentity(epic, id, wtDir)
		dirs = append(dirs, wt)
	}
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			continue
		}
		if rebasing, _ := history.RebaseInProgress(dir); rebasing {
			if err := history.AbortRebase(dir); err != nil {
				log.Warn("abort rebase", "dir", dir, "err", err)
			}
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.TicketTips)) {
		_, branch, wt := worktree.IterationIdentity(epic, id, wtDir)
		restore(wt, branch, m.TicketTips[id])
	}
	if m.FeatureTipAfter != "" {
		restore(feature, epic, m.FeatureTipAfter)
		if _, err := history.UndoWipCommit(feature); err != nil {
			log.Warn("undo feature wip commit", "epic", epic, "err", err)
		}
	}
	return lost
}

// Summary says whether every branch was put back.
func Summary(lost []string) string {
	if len(lost) == 0 {
		return "branches restored"
	}
	return rebasepanel.NotRestored + strings.Join(lost, ", ")
}

// restoreBranch resets the branch in its worktree when that exists, so the
// files follow, else moves the ref alone.
func restoreBranch(repo, wt, branch, tip string) error {
	_, err := os.Stat(wt)
	switch {
	case err == nil:
		return history.ResetHard(wt, tip)
	case errors.Is(err, os.ErrNotExist):
		return git.UpdateRef(repo, "refs/heads/"+branch, tip)
	}
	return err
}
