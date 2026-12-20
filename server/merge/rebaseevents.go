package merge

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// The Rebase* helpers write the epic-level run-log events of a rebase onto
// main. Each appends one event to the epic's log in the project dir pdir.

func appendRebase(pdir, epic string, typ events.Type, ticket, reason, outcome string) error {
	return runlog.AppendEvent(pdir, epic, runlog.Event{
		Type: string(typ), Ticket: ticket, Reason: reason, Outcome: outcome,
	})
}

// RebaseStarted records that the epic's rebase began.
func RebaseStarted(pdir, epic string) error {
	return appendRebase(pdir, epic, events.RebaseStarted, "", "", "")
}

// RebaseStep records one step of the rebase; step names it.
func RebaseStep(pdir, epic, step string) error {
	return appendRebase(pdir, epic, events.RebaseStep, "", step, "")
}

// RebaseConflictStarted records the conflict agent starting on files.
func RebaseConflictStarted(pdir, epic, step, files string) error {
	return appendRebase(pdir, epic, events.RebaseConflict, "", step+": "+files, "")
}

// RebaseConflictEnded records the conflict agent ending with outcome.
func RebaseConflictEnded(pdir, epic, step, files, outcome string) error {
	return appendRebase(pdir, epic, events.RebaseConflict, "", step+": "+files, outcome)
}

// RebaseTicketOldBase records that ticket stayed on its old base; reason is the
// error of its own failed rebase, empty when its base did not move.
func RebaseTicketOldBase(pdir, epic, ticket, reason string) error {
	return appendRebase(pdir, epic, events.RebaseTicketOldBase, ticket, reason, "")
}

// RebaseFinished records that the rebase finished.
func RebaseFinished(pdir, epic string) error {
	return appendRebase(pdir, epic, events.RebaseFinished, "", "", "")
}

// RebaseFailed records the rebase failing at step; reason holds the cause and
// the conflicting files.
func RebaseFailed(pdir, epic, step, reason string) error {
	return appendRebase(pdir, epic, events.RebaseFailed, "", step+": "+reason, "")
}

// RebasePushRefused records the push being refused; pushErr is the push error.
func RebasePushRefused(pdir, epic, pushErr string) error {
	return appendRebase(pdir, epic, events.RebasePushRefused, "", pushErr, "")
}

// RebaseAbandoned records that the rebase was abandoned.
func RebaseAbandoned(pdir, epic string) error {
	return appendRebase(pdir, epic, events.RebaseAbandoned, "", "", "")
}

// recoverEpicRebase settles an epic a crash left in rebase_state "rebasing":
// no branch stays half rebased, and the epic ends as a failed rebase for the
// Person to act on. It reports whether the epic was rebasing, so the caller
// skips the merge-lock recovery, which would read a rebase lock as an orphan.
// It is a function, not a Merger method, to keep Merger within its size limit.
func recoverEpicRebase(s *Merger, projectDir, epicPath string) (bool, error) {
	if tickets.LoadEpicAt(epicPath).RebaseState != tickets.RebaseStateRebasing {
		return false, nil
	}
	lockDir, err := s.projects.MergeLockDir(epicPath)
	if err != nil {
		return true, err
	}
	if owner, err := rlmerge.OrphanMergeLock(lockDir); err != nil || (owner != nil && owner.Alive()) {
		return true, err
	}
	marker, err := rlmerge.ReadRebaseMarker(lockDir)
	if err != nil {
		return true, err
	}
	project := tickets.ProjectName(projectDir)
	_, repo, err := s.projects.Of(project)
	if err != nil {
		return true, err
	}
	epic := filepath.Base(epicPath)
	if marker != nil {
		restoreRebaseBranches(s.log, s.projects.WorktreeDir(project), epic, repo, *marker)
	}
	fields := map[string]any{"rebase_state": tickets.RebaseStateFailed, "rebase_reason": tickets.RebaseReasonFailed}
	if err := epicstamp.OverwriteEpicFields(epicPath, fields); err != nil {
		return true, fmt.Errorf("marking the rebase failed: %w", err)
	}
	if err := RebaseFailed(projectDir, epic, "restart", "the server stopped during the rebase; branches restored"); err != nil {
		return true, err
	}
	if err := rlmerge.ClearRebaseMarker(lockDir); err != nil {
		return true, err
	}
	if err := rlmerge.ReleaseMergeLock(lockDir); err != nil {
		return true, fmt.Errorf("releasing the rebase lock: %w", err)
	}
	s.chat.RebaseFailed(project, s.projects.ChatOverride(project), epic, "the server stopped during the rebase; branches restored")
	s.log.Info("restored a rebase interrupted by a restart", "epic", epicPath, "marker", marker != nil)
	return true, nil
}

// restoreRebaseBranches aborts a half-done rebase in each worktree the marker
// names, then puts every branch back. Best effort per branch: one failure must
// not leave the others half rebased.
func restoreRebaseBranches(log *slog.Logger, wtDir, epic, repo string, m rlmerge.RebaseMarker) {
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
	for id, tip := range m.TicketTips {
		_, branch, wt := worktree.IterationIdentity(epic, id, wtDir)
		restoreBranch(log, repo, wt, branch, tip)
	}
	if m.FeatureTipAfter != "" {
		restoreBranch(log, repo, feature, epic, m.FeatureTipAfter)
		if _, err := history.UndoWipCommit(feature); err != nil {
			log.Warn("undo feature wip commit", "epic", epic, "err", err)
		}
	}
}

// restoreBranch resets the branch in its worktree when that exists, so the
// files follow, else moves the ref alone.
func restoreBranch(log *slog.Logger, repo, wt, branch, tip string) {
	var err error
	if _, statErr := os.Stat(wt); statErr == nil {
		err = history.ResetHard(wt, tip)
	} else if errors.Is(statErr, os.ErrNotExist) {
		err = git.UpdateRef(repo, "refs/heads/"+branch, tip)
	} else {
		err = statErr
	}
	if err != nil {
		log.Warn("restore branch", "branch", branch, "err", err)
	}
}

// RebaseStepPushed is the last step of the panel after a push again.
const RebaseStepPushed = "pushed"

// refusePush marks rebase_push refused, logs it and notifies.
func refusePush(s *Merger, m mergeEpicRef, reason string) {
	if err := epicstamp.OverwriteEpicFields(m.epic.Path, map[string]any{"rebase_push": "refused"}); err != nil {
		s.log.Warn("marking the push refused", "epic", m.root, "err", err)
	}
	_ = RebasePushRefused(m.dir, m.root.Epic, reason)
	s.chat.RebasePushRefused(m.root.Project, s.projects.ChatOverride(m.root.Project), m.root.Epic, reason)
}

func needRefusedPush(m mergeEpicRef) (wire.QueueResult, bool) {
	if m.epic.RebasePush != "refused" {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the push of %s was not refused", m.root)), true
	}
	return wire.QueueResult{}, false
}

// RebasePushPreview fetches the epic branch and lists the remote commits that
// are not on the local branch: the ones a push again would overwrite.
func RebasePushPreview(s *Merger, req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.loadMergeEpic(req)
	if err != nil {
		return mergeVerbError(err)
	}
	if res, refused := needRefusedPush(m); refused {
		return res, nil
	}
	epic := m.root.Epic
	if err := git.Fetch(m.repo, "origin"); err != nil {
		return wire.QueueResult{}, err
	}
	out, _, err := git.Run(m.repo, nil, "log", "--format=%h %s", "refs/heads/"+epic+"..refs/remotes/origin/"+epic)
	if err != nil {
		return wire.QueueResult{}, err
	}
	var commits []string
	if out = strings.TrimSpace(out); out != "" {
		commits = strings.Split(out, "\n")
	}
	return wire.QueueResult{RemoteCommits: commits}, nil
}

// RebasePushAgain overwrites the remote epic branch on purpose, with a lease on
// the remote tip read now. A refusal leaves rebase_push refused.
func RebasePushAgain(s *Merger, req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.loadMergeEpic(req)
	if err != nil {
		return mergeVerbError(err)
	}
	if res, refused := needRefusedPush(m); refused {
		return res, nil
	}
	epic := m.root.Epic
	tip, err := git.RemoteBranchTip(m.repo, "origin", epic)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if tip == "" {
		refusePush(s, m, "the remote branch is gone")
		return queue.Refusal(wire.ReasonEpicNotOpen, "the remote branch is gone"), nil
	}
	if err := git.PushBranchForceWithLeaseAt(m.repo, "origin", epic, tip); err != nil {
		refusePush(s, m, err.Error())
		return queue.Refusal(wire.ReasonEpicNotOpen, "the push was refused: "+err.Error()), nil
	}
	if err := epicstamp.ClearEpicFields(m.epic.Path, "rebase_push"); err != nil {
		return wire.QueueResult{}, err
	}
	s.rebase.set(m.root, func(p *RebaseProgress) { *p = RebaseProgress{Step: RebaseStepPushed} })
	_ = RebaseStep(m.dir, epic, "pushed again")
	return wire.QueueResult{}, nil
}
