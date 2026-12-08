package gitops

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/ticketgit"
)

// MergeResult is the `gx merge <branch> --json` payload.
type MergeResult struct {
	Status       string `json:"status"` // "merged" or "needs_rebase"
	Branch       string `json:"branch,omitempty"`
	Target       string `json:"target,omitempty"`
	WorktreePath string `json:"worktree_path"`
	// StartingPoint is where a stacked branch's own work starts: rebase it
	// with `--onto <trunk> <point>`.
	StartingPoint string `json:"starting_point,omitempty"`
}

// runMerge is the deterministic core of `gx merge <branch>` (see ADR 0015):
// it resolves branchArg to a real branch name, squashes a branch of ticket
// commits into one (ADR 0055), attempts a fast-forward-only merge of it into
// the repo's trunk — never cwd's current branch — and reports the outcome to w.
// It never rebases, never pushes, and stops without further mutation on a
// non-fast-forward refusal. An epic with a pull request is refused: it is
// merged on GitHub.
func runMerge(dirs config.Dirs, cwd, branchArg string, jsonOut bool, w io.Writer) error {
	repo, err := ticketgit.OpenRepoDirs(dirs, cwd)
	if repo == nil {
		return fmt.Errorf("not inside a git repo: %w", err)
	}
	if err != nil {
		return err
	}

	worktrees, err := git.ListWorktrees(*repo)
	if err != nil {
		return err
	}

	branch := resolveMergeBranch(branchArg, worktrees)

	epic, err := findBranchEpic(dirs, repo.Root, branch)
	if err != nil {
		return err
	}
	if epic != nil && epic.PRNumber != 0 {
		return fmt.Errorf("epic %s has pull request #%d (%s); merge it on GitHub", epic.Name, epic.PRNumber, epic.PRURL)
	}

	if err := merge.SquashEpicBranch(*repo, repo.Trunk, branch, epic); err != nil {
		return err
	}

	outcome, err := history.MergeBranchInto(*repo, worktrees, branch, repo.Trunk)
	if err != nil {
		return err
	}

	result := MergeResult{Status: "merged", Target: repo.Trunk}
	if outcome.Merged {
		if err := stampMergedEpic(epic); err != nil {
			return fmt.Errorf("merged %s onto %s, but stamping merged_at failed: %w", branch, repo.Trunk, err)
		}
	} else {
		result = MergeResult{
			Status:       "needs_rebase",
			Branch:       outcome.Branch,
			Target:       outcome.Target,
			WorktreePath: outcome.WorktreePath,
		}
		var names []string
		if epic != nil {
			names = merge.EpicNames(*epic)
		}
		if result.StartingPoint, err = merge.StartingPoint(repo.Root, repo.Trunk, branch, names); err != nil {
			return err
		}
	}

	if jsonOut {
		return printMergeJSON(w, result)
	}
	printMergeText(w, result)
	return nil
}

// findBranchEpic returns the loop-work epic that branch belongs to, or nil for
// a branch of no epic or a repo no project registers. The folder name wins
// because the server builds an epic on that branch; the slice branch covers a
// renamed epic and a Design's listed branch.
func findBranchEpic(dirs config.Dirs, repoRoot, branch string) (*tickets.Epic, error) {
	cfg, err := dirs.Load()
	if err != nil {
		return nil, err
	}
	projectDir, err := tickets.ProjectDir(cfg.TicketStore.Path, repoRoot)
	if errors.Is(err, tickets.ErrNoProject) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	epics, err := tickets.Load(projectDir)
	if err != nil {
		return nil, err
	}
	epics = slices.DeleteFunc(epics, func(e tickets.Epic) bool { return !e.HasTicketMD || !e.HoldsLoopWork() })
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == branch })
	if i < 0 {
		i = slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.SliceBranch() == branch })
	}
	if i < 0 {
		return nil, nil
	}
	return &epics[i], nil
}

// stampMergedEpic stamps merged_at on epic, if any. completed_at is left
// alone: it records the epic's outcome, not its merge.
func stampMergedEpic(epic *tickets.Epic) error {
	if epic == nil {
		return nil
	}
	return epicstamp.StampEpicMerged(epic.Path, time.Now().UTC())
}

// resolveMergeBranch follows the existing worktree listing when arg matches a
// worktree's directory basename (e.g. a nested "ralph-loop/..." branch
// checked out under a shorter worktree dir name), otherwise treats arg as a
// literal branch name.
func resolveMergeBranch(arg string, worktrees []git.Worktree) string {
	for _, wt := range worktrees {
		if wt.Name == arg {
			return wt.Branch
		}
	}
	return arg
}

func printMergeJSON(w io.Writer, result MergeResult) error {
	b, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "%s\n", b)
	return err
}

func printMergeText(w io.Writer, result MergeResult) {
	switch result.Status {
	case "merged":
		fmt.Fprintf(w, "merged onto %s\n", result.Target)
	case "needs_rebase":
		fmt.Fprintf(w, "needs rebase: %s onto %s\n", result.Branch, result.Target)
		if result.WorktreePath != "" {
			fmt.Fprintf(w, "worktree: %s\n", result.WorktreePath)
		}
		if result.StartingPoint != "" {
			fmt.Fprintf(w, "starting point: %s\n", result.StartingPoint)
		}
	}
}
