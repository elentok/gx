package merge

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/merge/rebaselist"
	"github.com/elentok/gx/server/merge/rebasepanel"
	"github.com/elentok/gx/server/merge/rebaserestore"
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
	var lost []string
	if marker != nil {
		lost = rebaserestore.Branches(s.log, projectDir, s.projects.WorktreeDir(project), epic, repo, *marker)
	}
	fields := map[string]any{"rebase_state": tickets.RebaseStateFailed, "rebase_reason": tickets.RebaseReasonFailed}
	if err := epicstamp.OverwriteEpicFields(epicPath, fields); err != nil {
		return true, fmt.Errorf("marking the rebase failed: %w", err)
	}
	reason := "the server stopped during the rebase; " + rebaserestore.Summary(lost)
	if err := RebaseFailed(projectDir, epic, "restart", reason); err != nil {
		return true, err
	}
	if err := rlmerge.ClearRebaseMarker(lockDir); err != nil {
		return true, err
	}
	if err := rlmerge.ReleaseMergeLock(lockDir); err != nil {
		return true, fmt.Errorf("releasing the rebase lock: %w", err)
	}
	s.chat.RebaseFailed(project, s.projects.ChatOverride(project), epic, reason)
	s.log.Info("restored a rebase interrupted by a restart", "epic", epicPath, "marker", marker != nil)
	return true, nil
}

// RebaseStepPushed is the last step of the panel after a push again.
const RebaseStepPushed = "pushed"

// refusePush marks rebase_push refused, logs it and notifies.
func refusePush(s *Merger, m mergeEpicRef, reason string) {
	if err := epicstamp.OverwriteEpicFields(m.epic.Path, map[string]any{"rebase_push": tickets.RebasePushRefused}); err != nil {
		s.log.Warn("marking the push refused", "epic", m.root, "err", err)
	}
	_ = RebasePushRefused(m.dir, m.root.Epic, reason)
	s.chat.RebasePushRefused(m.root.Project, s.projects.ChatOverride(m.root.Project), m.root.Epic, reason)
}

func needRefusedPush(m mergeEpicRef) (wire.QueueResult, bool) {
	if m.epic.RebasePush != tickets.RebasePushRefused {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the push of %s was not refused", m.root)), true
	}
	return wire.QueueResult{}, false
}

// RebasePreview is the data of the "Rebase on main" confirm. It is a verb, not
// part of a snapshot, as it asks origin.
func RebasePreview(s *Merger, req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.loadMergeEpic(req)
	if err != nil {
		return mergeVerbError(err)
	}
	preview, err := rebaselist.Preview(m.listSource(s.projects.WorktreeDir(m.root.Project)), s.registry.List())
	if err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{RebasePreview: preview}, nil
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
	out, _, err := git.Run(m.repo, nil, "log", "--reverse", "--format=%h %s (%an)", "refs/heads/"+epic+"..refs/remotes/origin/"+epic)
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
	_ = RebaseStep(m.dir, epic, rebasepanel.PushedAgain)
	return wire.QueueResult{}, nil
}
