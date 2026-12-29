package merge

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/deps"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/verify"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

// RecoverMerges runs before anything is scheduled. A merge lock whose owner is
// dead and that has no conflict marker means a merge was in flight when a
// process died: clear the lock, then let verify say whether the ticket merged.
func (s *Merger) RecoverMerges() {
	dirs, err := tickets.ProjectDirs(s.cfg.TicketStore)
	if err != nil {
		s.log.Warn("recover merges", "err", err)
		return
	}
	for _, dir := range dirs {
		epics, err := tickets.Load(dir)
		if err != nil {
			s.log.Warn("recover merges", "project", dir, "err", err)
			continue
		}
		for _, e := range epics {
			if s.recoverRebase != nil {
				if rebased, err := s.recoverRebase(dir, e.Path); err != nil {
					s.log.Warn("recover rebase", "epic", e.Path, "err", err)
					continue
				} else if rebased {
					continue
				}
			}
			if err := s.recoverEpicMerge(dir, e.Path); err != nil {
				s.log.Warn("recover merge", "epic", e.Path, "err", err)
			}
		}
	}
}

func (s *Merger) recoverEpicMerge(projectDir, epicPath string) error {
	lockDir, err := s.projects.MergeLockDir(epicPath)
	if err != nil {
		return err
	}
	owner, err := rlmerge.OrphanMergeLock(lockDir)
	if err != nil || owner == nil || owner.Alive() {
		return err
	}
	if err := rlmerge.ReleaseMergeLock(lockDir); err != nil {
		return fmt.Errorf("clearing orphan merge lock: %w", err)
	}
	s.log.Info("cleared orphan merge lock", "epic", epicPath, "owner", owner.Describe())
	if owner.Ticket == "" {
		return nil
	}

	project := tickets.ProjectName(projectDir)
	_, repo, err := s.projects.Of(project)
	if err != nil {
		return err
	}
	epic := filepath.Base(epicPath)
	owned := tickets.Address{Project: project, Epic: epic, ID: owner.Ticket}
	runner := s.host.RecoveryDeps(owned).Runner
	run, err := repair.DefaultVerifyRun(epicPath, repo, runner)
	if err != nil {
		return err
	}
	if run.MergeLockStateDir, err = s.projects.LockStateDir(); err != nil {
		return err
	}
	run.ID = owner.Ticket
	child, claimed, err := ralphloop.ClaimedConflictChild(projectDir, epic, owner.Ticket)
	if err != nil {
		return err
	}
	if claimed {
		return s.recoverConflictedMerge(projectDir, owned, child, runner, run.FeatureWorktree)
	}
	res, err := repair.Verify(run)
	if err != nil {
		return err
	}
	_, t, err := repair.FindEpicTicket(epicPath, owner.Ticket)
	if err != nil {
		return err
	}
	addr := tickets.Address{Project: project, Epic: epic, ID: t.Identifier}.String()

	v := res.Tickets[0]
	s.log.Info("verified interrupted merge", "ticket", addr, "merging", v.Merging, "evidence", v.Evidence)
	switch v.Merging {
	case verify.MergingMerged:
		ev := runlog.Event{Outcome: string(rlmerge.Merged), SHA: v.SHA}
		if err := ticketlog.EndOpenRound(t.Path, ticketlog.SourceGx, ticketlog.HowManualMerge, "manual-merge"); err != nil {
			return fmt.Errorf("end pause round of %s: %w", addr, err)
		}
		if err := ticketops.RecordManualMerge(projectDir, epic, t.Identifier, t.Path, t.IsDone(), ev); err != nil {
			return fmt.Errorf("finishing merge of %s: %w", addr, err)
		}
		s.events.Publish(wire.EventTicketDone, addr)
	case verify.MergingRecoverable:
		if err := abortHalfPick(s.projects.DefaultDeps(), run.FeatureWorktree); err != nil {
			return fmt.Errorf("rolling back merge of %s: %w", addr, err)
		}
		s.events.Publish(wire.EventMergeRolledBack, addr)
	default:
		reason := fmt.Sprintf("merge interrupted by a crash (lock owner %s) and verify cannot tell whether it merged: %s", owner.Describe(), v.Merging)
		if err := s.writer.Pause(projectDir, tickets.Address{Project: project, Epic: epic, ID: t.Identifier}, t.Path, events.AmbiguousMerge, reason, runs.Run{}); err != nil {
			return fmt.Errorf("pausing %s: %w", addr, err)
		}
	}
	return nil
}

// recoverConflictedMerge handles an interrupted merge that had handed its
// conflict to child. Verify cannot judge it: the pick belongs to the resolver,
// and the next merge of parent settles child.
func (s *Merger) recoverConflictedMerge(projectDir string, parent tickets.Address, child tickets.Ticket, runner agentrunner.Runner, featureWorktree string) error {
	label := worktree.ConflictLabel(child.Identifier)
	// Asked even when the pick is clear: adopting the session here is what lets
	// that next merge find it.
	live, err := resolverLive(runner, label)
	if err != nil {
		return fmt.Errorf("looking for conflict-resolution agent %s: %w", label, err)
	}
	if live {
		s.log.Info("kept the cherry-pick of a live resolver", "ticket", parent.String(), "agent", label)
		return nil
	}
	// A held resolver is resumed once the login works, into this same pick.
	if s.savedLoginHold(parent) {
		s.log.Info("kept the cherry-pick of a held resolver", "ticket", parent.String(), "agent", label)
		return nil
	}
	d := s.projects.DefaultDeps()
	inProgress, err := d.CherryPickInProgress(featureWorktree)
	if err != nil {
		return err
	}
	if !inProgress {
		s.log.Info("left a resolved cherry-pick to the next merge", "ticket", parent.String(), "agent", label)
		return nil
	}
	if err := abortHalfPick(d, featureWorktree); err != nil {
		return fmt.Errorf("rolling back merge of %s: %w", parent, err)
	}
	addr := tickets.Address{Project: parent.Project, Epic: parent.Epic, ID: child.Identifier}
	reason := fmt.Sprintf("conflict-resolution agent %s is gone with the cherry-pick still in progress; gx aborted it after a restart", label)
	if err := s.writer.Pause(projectDir, addr, child.Path, events.IterationError, reason, runs.Run{}); err != nil {
		return fmt.Errorf("pausing %s: %w", addr, err)
	}
	s.events.Publish(wire.EventMergeRolledBack, parent.String())
	return nil
}

// resolverLive reports whether label's agent still runs, adopting a session an
// earlier server left behind. A nil runner cannot host one.
func resolverLive(runner agentrunner.Runner, label string) (bool, error) {
	if runner == nil {
		return false, nil
	}
	_, found, err := runner.Find(label)
	if err != nil || found {
		return found, err
	}
	re, ok := runner.(sessions.Reattacher)
	if !ok {
		return false, nil
	}
	_, verdict, err := re.Reattach(label)
	if errors.Is(err, agentrunner.ErrNotFound) {
		return false, nil
	}
	return verdict == nativerunner.VerdictLive, err
}

// abortHalfPick drops a cherry-pick the crashed merge left in progress.
func abortHalfPick(d deps.Deps, featureWorktree string) error {
	inProgress, err := d.CherryPickInProgress(featureWorktree)
	if err != nil || !inProgress {
		return err
	}
	return d.AbortCherryPick(featureWorktree)
}
