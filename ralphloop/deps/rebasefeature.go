package deps

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// FeatureRebase describes the rebase of an epic's feature branch onto trunk.
type FeatureRebase struct {
	// Dir is the feature worktree.
	Dir string
	// OldBase is the upstream of the replay: the commits above it move. The
	// pre-WIP tip is not it, as that would replay only the WIP commit.
	OldBase string
	Trunk   string
	// Resolve has the conflict agent finish the stopped rebase in Dir.
	Resolve func() error
}

// RebaseFeatureBranch rebases the feature branch onto trunk and undoes the WIP
// commit. On a conflict Resolve runs, and a rebase it leaves stopped on
// resolved files is continued. A failure aborts a rebase still stopped and
// returns an error naming the step and the conflicting files; the caller
// restores the branches.
func RebaseFeatureBranch(r FeatureRebase) error {
	out, err := git.RebaseOnto(r.Dir, r.Trunk, r.OldBase)
	if err != nil {
		rebasing, rerr := history.RebaseInProgress(r.Dir)
		if rerr != nil || !rebasing {
			return fmt.Errorf("rebasing the feature branch onto %s: %s: %w", r.Trunk, strings.TrimSpace(out), err)
		}
		files := git.ConflictedFiles(r.Dir)
		if err := finishWithAgent(r.Dir, r.Resolve); err != nil {
			if rebasing, _ := history.RebaseInProgress(r.Dir); rebasing {
				_ = history.AbortRebase(r.Dir)
			}
			return fmt.Errorf("resolving the rebase onto %s (conflicting files: %s): %w", r.Trunk, strings.Join(files, ", "), err)
		}
	}
	if _, err := history.UndoWipCommit(r.Dir); err != nil {
		return fmt.Errorf("undoing the work-in-progress commit: %w", err)
	}
	return nil
}

// finishWithAgent runs the agent, then continues the rebase in dir while it is
// still stopped with every conflict resolved. The idle signal is not trusted
// alone: the rebase state is the ground truth.
func finishWithAgent(dir string, resolve func() error) error {
	if err := resolve(); err != nil {
		return err
	}
	for {
		rebasing, err := history.RebaseInProgress(dir)
		if err != nil {
			return fmt.Errorf("checking the rebase state: %w", err)
		}
		if !rebasing {
			return nil
		}
		if files := git.ConflictedFiles(dir); len(files) > 0 {
			return fmt.Errorf("the agent finished with conflicts left in %s", strings.Join(files, ", "))
		}
		env := append(git.NonInteractiveEnv(), "GIT_EDITOR=true")
		if _, stderr, err := git.Run(dir, env, "rebase", "--continue"); err != nil {
			if files := git.ConflictedFiles(dir); len(files) > 0 {
				return fmt.Errorf("the rebase stopped on another conflict in %s", strings.Join(files, ", "))
			}
			return fmt.Errorf("git rebase --continue: %s: %w", strings.TrimSpace(stderr), err)
		}
	}
}
