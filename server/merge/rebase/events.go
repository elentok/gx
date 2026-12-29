package rebase

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	rlmerge "github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/merge/rebaselist"
	"github.com/elentok/gx/server/merge/rebasepanel"
	"github.com/elentok/gx/server/merge/rebaserestore"
	"github.com/elentok/gx/server/merge/rebasestamp"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// The exported helpers below write the epic-level run-log events of a rebase onto
// main. Each appends one event to the epic's log in the project dir pdir.

func appendRebase(pdir, epic string, typ events.Type, ticket, reason, outcome string) error {
	return runlog.AppendEvent(pdir, epic, runlog.Event{
		Type: string(typ), Ticket: ticket, Reason: reason, Outcome: outcome,
	})
}

// Started records that the epic's rebase began.
func Started(pdir, epic string) error {
	return appendRebase(pdir, epic, events.RebaseStarted, "", "", "")
}

// Step records one step of the rebase; step names it.
func Step(pdir, epic, step string) error {
	return appendRebase(pdir, epic, events.RebaseStep, "", step, "")
}

// ConflictStarted records the conflict agent starting on files.
func ConflictStarted(pdir, epic, step, files string) error {
	return appendRebase(pdir, epic, events.RebaseConflict, "", step+": "+files, "")
}

// ConflictEnded records the conflict agent ending with outcome.
func ConflictEnded(pdir, epic, step, files, outcome string) error {
	return appendRebase(pdir, epic, events.RebaseConflict, "", step+": "+files, outcome)
}

// TicketOldBase records that ticket stayed on its old base; reason is the
// error of its own failed rebase, empty when its base did not move.
func TicketOldBase(pdir, epic, ticket, reason string) error {
	return appendRebase(pdir, epic, events.RebaseTicketOldBase, ticket, reason, "")
}

// Finished records that the rebase finished.
func Finished(pdir, epic string) error {
	return appendRebase(pdir, epic, events.RebaseFinished, "", "", "")
}

// Failed records the rebase failing at step; reason holds the cause and
// the conflicting files.
func Failed(pdir, epic, step, reason string) error {
	return appendRebase(pdir, epic, events.RebaseFailed, "", step+": "+reason, "")
}

// PushRefused records the push being refused; pushErr is the push error.
func PushRefused(pdir, epic, pushErr string) error {
	return appendRebase(pdir, epic, events.RebasePushRefused, "", pushErr, "")
}

// Abandoned records that the rebase was abandoned.
func Abandoned(pdir, epic string) error {
	return appendRebase(pdir, epic, events.RebaseAbandoned, "", "", "")
}

// Recover settles an epic a crash left in rebase_state "rebasing":
// no branch stays half rebased, and the epic ends as a failed rebase for the
// Person to act on. It reports whether the epic was rebasing, so the caller
// skips the merge-lock recovery, which would read a rebase lock as an orphan.
func (s *Rebaser) Recover(projectDir, epicPath string) (bool, error) {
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
	if err := rebasestamp.State(epicPath, tickets.RebaseStateFailed, tickets.RebaseReasonFailed); err != nil {
		return true, fmt.Errorf("marking the rebase failed: %w", err)
	}
	reason := "the server stopped during the rebase; " + rebaserestore.Summary(lost)
	if err := Failed(projectDir, epic, "restart", reason); err != nil {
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

// StepPushed is the last step of the panel after a push again.
const StepPushed = "pushed"

// refusePush marks rebase_push refused, logs it and notifies.
func (s *Rebaser) refusePush(m merge.LoadedEpic, reason string) {
	if err := rebasestamp.Push(m.Epic.Path, tickets.RebasePushRefused); err != nil {
		s.log.Warn("marking the push refused", "epic", m.Root, "err", err)
	}
	_ = PushRefused(m.Dir, m.Root.Epic, reason)
	s.chat.RebasePushRefused(m.Root.Project, s.projects.ChatOverride(m.Root.Project), m.Root.Epic, reason)
}

func needRefusedPush(m merge.LoadedEpic) (wire.QueueResult, bool) {
	if !m.Epic.PushRefused() {
		return queue.Refusal(wire.ReasonEpicNotOpen, fmt.Sprintf("the push of %s was not refused", m.Root)), true
	}
	return wire.QueueResult{}, false
}

// Preview is the data of the "Rebase on main" confirm. It is a verb, not
// part of a snapshot, as it asks origin.
func (s *Rebaser) Preview(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.merger.LoadEpic(req)
	if err != nil {
		return merge.VerbError(err)
	}
	preview, err := rebaselist.Preview(listSource(m, s.projects.WorktreeDir(m.Root.Project)), s.registry.List())
	if err != nil {
		return wire.QueueResult{}, err
	}
	return wire.QueueResult{RebasePreview: preview}, nil
}

// PushPreview fetches the epic branch and lists the remote commits that
// are not on the local branch: the ones a push again would overwrite.
func (s *Rebaser) PushPreview(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.merger.LoadEpic(req)
	if err != nil {
		return merge.VerbError(err)
	}
	if res, refused := needRefusedPush(m); refused {
		return res, nil
	}
	epic := m.Root.Epic
	if err := git.Fetch(m.Repo, "origin"); err != nil {
		return wire.QueueResult{}, err
	}
	out, _, err := git.Run(m.Repo, nil, "log", "--reverse", "--format=%h %s (%an)", "refs/heads/"+epic+"..refs/remotes/origin/"+epic)
	if err != nil {
		return wire.QueueResult{}, err
	}
	var commits []string
	if out = strings.TrimSpace(out); out != "" {
		commits = strings.Split(out, "\n")
	}
	return wire.QueueResult{RemoteCommits: commits}, nil
}

// PushAgain overwrites the remote epic branch on purpose, with a lease on
// the remote tip read now. A refusal leaves rebase_push refused.
func (s *Rebaser) PushAgain(req wire.QueueRequest) (wire.QueueResult, error) {
	m, err := s.merger.LoadEpic(req)
	if err != nil {
		return merge.VerbError(err)
	}
	if res, refused := needRefusedPush(m); refused {
		return res, nil
	}
	epic := m.Root.Epic
	tip, err := git.RemoteBranchTip(m.Repo, "origin", epic)
	if err != nil {
		return wire.QueueResult{}, err
	}
	if tip == "" {
		s.refusePush(m, "the remote branch is gone")
		return queue.Refusal(wire.ReasonEpicNotOpen, "the remote branch is gone"), nil
	}
	if err := git.PushBranchForceWithLeaseAt(m.Repo, "origin", epic, tip); err != nil {
		s.refusePush(m, err.Error())
		return queue.Refusal(wire.ReasonEpicNotOpen, "the push was refused: "+err.Error()), nil
	}
	if err := rebasestamp.Push(m.Epic.Path, ""); err != nil {
		return wire.QueueResult{}, err
	}
	s.set(m.Root, func(p *Progress) { *p = Progress{Step: StepPushed} })
	_ = Step(m.Dir, epic, rebasepanel.PushedAgain)
	return wire.QueueResult{}, nil
}
