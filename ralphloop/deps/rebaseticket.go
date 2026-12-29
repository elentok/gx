package deps

import (
	"fmt"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
)

// TicketBranch is one ticket branch of a rebased epic.
type TicketBranch struct {
	ID string
	// Dir is the ticket's own worktree, where its branch is checked out.
	Dir string
	// Tip is the branch's marker tip, the old base of the tickets cut from it.
	Tip string
	// Parent is the ID of the ticket this one is cut from; empty for the
	// feature branch.
	Parent string
	// Waiting is a terminal ticket (done and waiting to merge, or cancelled):
	// it never moves.
	Waiting bool
}

// TicketRebase describes the rebase of every ticket branch after the feature
// branch moved from FeatureOld to FeatureNew (neither holds a WIP commit).
type TicketRebase struct {
	FeatureOld, FeatureNew string
	Tickets                []TicketBranch
	// Resolve has the conflict agent finish the stopped rebase in t.Dir.
	Resolve func(t TicketBranch) error
	// Starting, when set, runs before t's own rebase.
	Starting func(t TicketBranch)
	// AlreadyRebased, when set, runs when t holds its base's new tip already.
	AlreadyRebased func(t TicketBranch)
	// Rebased runs after t was rebased onto newBase (the rebase note).
	Rebased func(t TicketBranch, newBase string) error
	// Straggler runs when t keeps its old tip; cause is the error of its own
	// rebase, which failed and was undone, or nil when its base did not move.
	Straggler func(t TicketBranch, cause error) error
}

// RebaseTicketBranches rebases each ticket after its base, in chain order, with
// the base's old tip as the upstream. A branch whose base did not move is left
// alone; a failed branch alone is restored, and every branch cut from it or from
// a waiting ticket is a straggler. A branch that already holds its base's new
// tip is skipped, so a second run only retries the stragglers.
func RebaseTicketBranches(r TicketRebase) error {
	byID := make(map[string]TicketBranch, len(r.Tickets))
	for _, t := range r.Tickets {
		byID[t.ID] = t
	}
	// moved holds the new tip of each branch that was rebased.
	moved := map[string]string{}
	done := map[string]bool{}
	var visit func(t TicketBranch) error
	visit = func(t TicketBranch) error {
		if done[t.ID] {
			return nil
		}
		done[t.ID] = true
		oldBase, newBase, baseOK := r.FeatureOld, r.FeatureNew, true
		if t.Parent != "" {
			p, ok := byID[t.Parent]
			if !ok {
				return fmt.Errorf("ticket %s is cut from unknown ticket %s", t.ID, t.Parent)
			}
			if err := visit(p); err != nil {
				return err
			}
			// A waiting or restored base has no entry: its dependents stay.
			newBase, baseOK = moved[p.ID]
			oldBase = p.Tip
		}
		if t.Waiting || t.Dir == "" {
			return nil
		}
		if !baseOK {
			return r.Straggler(t, nil)
		}
		if has, err := git.IsAncestor(t.Dir, newBase, "HEAD"); err == nil && has {
			// Already rebased, or its base never moved.
			tip, err := git.RevParse(t.Dir, "HEAD")
			if err != nil {
				return fmt.Errorf("reading the tip of ticket %s: %w", t.ID, err)
			}
			moved[t.ID] = tip
			if r.AlreadyRebased != nil {
				r.AlreadyRebased(t)
			}
			return nil
		}
		if r.Starting != nil {
			r.Starting(t)
		}
		if err := rebaseTicket(r, t, newBase, oldBase); err != nil {
			if serr := r.Straggler(t, err); serr != nil {
				return serr
			}
			return nil
		}
		tip, err := git.RevParse(t.Dir, "HEAD")
		if err != nil {
			return fmt.Errorf("reading the rebased tip of ticket %s: %w", t.ID, err)
		}
		moved[t.ID] = tip
		return r.Rebased(t, newBase)
	}
	for _, t := range r.Tickets {
		if err := visit(t); err != nil {
			return err
		}
	}
	return nil
}

// rebaseTicket rebases t.Dir's branch; on any failure the branch is back at its
// old tip with no rebase half done.
func rebaseTicket(r TicketRebase, t TicketBranch, newBase, oldBase string) error {
	out, err := git.RebaseOnto(t.Dir, newBase, oldBase)
	if err == nil {
		return nil
	}
	rebasing, rerr := history.RebaseInProgress(t.Dir)
	if rerr == nil && rebasing {
		err = finishWithAgent(t.Dir, func() error { return r.Resolve(t) })
	} else {
		err = fmt.Errorf("rebasing ticket %s: %s: %w", t.ID, out, err)
	}
	if err != nil {
		if rebasing, _ := history.RebaseInProgress(t.Dir); rebasing {
			_ = history.AbortRebase(t.Dir)
		}
		_, _, _ = git.Run(t.Dir, git.NonInteractiveEnv(), "reset", "--hard", t.Tip)
	}
	return err
}
