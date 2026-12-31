package merge

import (
	"errors"
	"fmt"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/schedule"
	"github.com/elentok/gx/server/merge/prrebase"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// finishPRMerge is the finish check of a PR merge ticket. A verified rebase is
// pushed and left for FinishMerge to close. One that is not pauses the epic, and
// a rejected push leaves it for the PR watcher to redo; both cancel the ticket,
// which still counts against the cap. An asking agent is left to FinishMerge.
func (s *Landing) finishPRMerge(addr tickets.Address, target func() (string, error), remoteTip, restoreTo string) finishCheck {
	return func(d deps.Deps, o ralphloop.OneIteration, w ralphloop.IterationWorktree, pane string) (ralphloop.FinishOutcome, bool, error) {
		var none ralphloop.FinishOutcome
		t, err := schema.ParseTicket(o.Ticket.Path)
		if err != nil || t.IterationStatus == schema.IterationStatusAsking {
			return none, false, err
		}
		onto, err := target()
		if err != nil {
			return none, false, err
		}
		_, fault, err := ralphloop.MergeFinishFault(d, o, w.Path, onto)
		if err != nil {
			return none, false, err
		}
		root := queue.RootOf(addr)
		reason := fault
		if fault == "" {
			err := prrebase.Push(w.Path, o.Epic, onto, remoteTip, restoreTo)
			if !errors.Is(err, prrebase.ErrPushFailed) {
				return none, false, err
			}
			s.log.Warn("push rebased pull request branch", "ticket", addr, "err", err)
			reason = err.Error()
		} else {
			rebasing, err := history.RebaseInProgress(w.Path)
			if err == nil && rebasing {
				err = history.AbortRebase(w.Path)
			}
			if err != nil {
				return none, false, fmt.Errorf("aborting the rebase in %s: %w", w.Path, err)
			}
			epic, ok := s.writer.FreshEpic(addr.Project, addr.Epic)
			if !ok {
				return none, false, fmt.Errorf("epic %s not found", addr.Epic)
			}
			// Before the cancel: a pending ticket keeps the watcher from forking another.
			s.merger.PauseEpic(root, epic, events.NeedsRebase, fmt.Sprintf(
				"needs rebase: the agent could not finish the rebase of %s onto %s; rebase it, then retry the rebase", o.Epic, onto))
		}
		out, err := ralphloop.CancelCommitless(d, o, w, pane, reason)
		if err != nil {
			return out, false, err
		}
		// A queued, all-done root completes, which would drop the pause.
		if _, err := queue.RemoveRootIf(s.merger.queue, root, func() bool {
			e, ok := s.writer.FreshEpic(addr.Project, addr.Epic)
			return ok && schedule.AllDone(e)
		}); err != nil {
			s.log.Warn("dequeue root", "root", root, "err", err)
		}
		s.events.Publish(wire.EventQueueChanged, root.String())
		return out, true, nil
	}
}
