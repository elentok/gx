package ralphloop

import (
	"errors"
	"fmt"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/ticketops"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// outcome is one iteration's or one merge's result.
type outcome struct {
	ticket tickets.Ticket
	err    error
	// built is true when this outcome is a build that finished with commits
	// ready to merge (ahead > 0): iteration_status: finished is already
	// written.
	built bool
	// pausedOnChild is true when this outcome is a merge outcome whose
	// cherry-pick hit errConflictResolutionUnresolved: the ticket was paused
	// (repair) on a conflict-resolution child, not merged — it stays claimed on
	// disk. err is nil on this path (pausing already handled the failure).
	pausedOnChild bool
	// childReason names the conflict-resolution child and why it failed, on a
	// pausedOnChild outcome; the server pauses the parent with it.
	childReason string
	// pickKept says that child's commits are still on the feature branch.
	pickKept bool
	// mergeDeferred is set by mergeOne when the merge lock was held or a human's
	// conflict marker is pending.
	mergeDeferred bool
	// holder names who made it wait, when known.
	holder string
	// dirty says which uncommitted changes made it wait, "" for any other cause.
	dirty string
}

// mergeDeferRetryInterval is how long the worker waits before retrying a merge
// it deferred; a var so tests can shorten it.
var mergeDeferRetryInterval = 2 * time.Second

// errMergeDeferred means a merge must wait: a human's conflict is pending.
var errMergeDeferred = errors.New("merge deferred")

// mergeDeferredError is errMergeDeferred that says why: the ticket whose
// resolver owns the feature worktree, or its uncommitted changes.
type mergeDeferredError struct{ holder, dirty string }

func (e *mergeDeferredError) Error() string {
	if e.dirty != "" {
		return "merge deferred: " + e.dirty
	}
	return "merge deferred: the conflict resolver of ticket " + e.holder + " owns the cherry-pick"
}

func (e *mergeDeferredError) Is(target error) bool { return target == errMergeDeferred }

// mergeLockHolder names who holds the epic's merge lock, "" when nobody does.
func mergeLockHolder(d deps.Deps, p iterationParams) string {
	dir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	if err != nil {
		return ""
	}
	if owner, err := merge.ReadMergeLock(dir); err == nil && owner != nil {
		return owner.Describe()
	}
	return ""
}

// pendingMergeConflict describes the person's conflicted merge that holds the
// feature worktree, "" when there is no readable marker.
func pendingMergeConflict(scratchDir, lockDir string) string {
	if lockDir == "" {
		return ""
	}
	m, err := merge.ReadMergeMarker(lockDir)
	if err != nil || m == nil {
		return ""
	}
	addr := tickets.Address{Project: tickets.ProjectName(scratchDir), Epic: m.Epic, ID: m.Ticket}.String()
	return fmt.Sprintf("a person's pending merge conflict on %s (merge marker in %s) holds the feature worktree."+
		"\nFinish it with `gx server tickets merge %s --continue` or drop it with `gx server tickets merge %s --abort`",
		addr, lockDir, addr, addr)
}

// loginHeldMergeLocks holds the merge lock dirs whose holder is in a Login
// hold. In memory is enough: only a run of this process holds for the login,
// and it releases its lock when it ends.
var loginHeldMergeLocks sync.Map

// markLoginHeldMergeLock is next, also recording the hold against lockDir.
func markLoginHeldMergeLock(lockDir string, next func(*claudeauth.LoginHold)) func(*claudeauth.LoginHold) {
	return func(hold *claudeauth.LoginHold) {
		if hold != nil {
			loginHeldMergeLocks.Store(lockDir, true)
		} else {
			loginHeldMergeLocks.Delete(lockDir)
		}
		if next != nil {
			next(hold)
		}
	}
}

// mergeLockDirFor is where an epic's merge lock and marker live, under d's lock
// state dir.
func mergeLockDirFor(d deps.Deps, scratchDir, epic string) (string, error) {
	return merge.MergeLockDirIn(d.MergeLockStateDir, filepath.Join(scratchDir, epic))
}

// mergeJob is the in-memory handoff from a build goroutine to the merge-queue
// worker: everything mergeCherryPick/markDoneStampingCloseMetadata/
// finishCleanup need that only exists as live-process state (pane/tab/
// sessionID/path), captured at the moment finishIteration discovered ahead >
// 0 commits ready to merge. None of this is persisted — the worker recomputes
// which ticket is eligible to merge from disk; this struct only carries what
// disk can't tell it.
type mergeJob struct {
	ticket    tickets.Ticket
	base      string
	branch    string
	sessionID string
	pane      string
	path      string // iteration worktree path, for the string(events.CherryPicked) log call
}

// builtAwaitingMergeError is finishIteration's signal that a build finished
// with commits ready to merge (ahead > 0): iteration_status: finished has
// already been written (see MarkBuiltAwaitingMerge), and job carries what the
// merge step needs to merge it later. It is not a real failure — every
// caller up the stack must recognize it via errors.As and route it to the
// merge step instead of treating it as an iteration error.
type builtAwaitingMergeError struct {
	job mergeJob
}

func (e *builtAwaitingMergeError) Error() string {
	return fmt.Sprintf("ticket %s built, queued to merge", e.job.ticket.Identifier)
}

// mergeQueueParams bundles the merge-queue worker's fixed-for-the-run inputs —
// everything mergeCherryPick/markDoneStampingCloseMetadata/finishCleanup need
// beyond what an individual mergeJob itself carries. Mirrors iterationParams
// minus the per-ticket fields (Ticket, Report) that mergeJob/the call site
// supply instead.
type mergeQueueParams struct {
	WritableDirectories []string
	// CodexPassEnv adds the Codex shell-environment overrides to the launch.
	CodexPassEnv bool

	WorkspaceID     string
	RepoDir         string
	WorktreeDir     string
	FeatureWorktree string
	FeatureBranch   string
	Agent           agent.AgentKind
	// Model and Effort are the resolved per-agent config a merged
	// conflict-resolution agent starts under (see agenttier.ResolveTier); empty
	// omits that one flag from the launch argv.
	Model      string
	Effort     string
	Skill      string
	ScratchDir string
	SmartZone  int
	Gate       *supervise.Gate
	Sink       runlog.EventSink

	onLoginHold func(*claudeauth.LoginHold)
	stopped     func() bool
	resumeHold  *supervise.SavedHold
}

// iterationParamsFor rebuilds the iterationParams mergeCherryPick/
// markDoneStampingCloseMetadata expect, scoped to job's ticket — the same
// shape launch's own construction in loop.go uses, minus FeatureLock (gone
// with the mutex this worker replaces).
func (lp mergeQueueParams) iterationParamsFor(job mergeJob) iterationParams {
	return iterationParams{
		WritableDirectories: lp.WritableDirectories,
		CodexPassEnv:        lp.CodexPassEnv,
		WorkspaceID:         lp.WorkspaceID,
		RepoDir:             lp.RepoDir,
		WorktreeDir:         lp.WorktreeDir,
		FeatureWorktree:     lp.FeatureWorktree,
		FeatureBranch:       lp.FeatureBranch,
		Agent:               lp.Agent,
		Model:               lp.Model,
		Effort:              lp.Effort,
		Skill:               lp.Skill,
		Ticket:              job.ticket,
		ScratchDir:          lp.ScratchDir,
		SmartZone:           lp.SmartZone,
		Gate:                lp.Gate,
		Sink:                lp.Sink,
		onLoginHold:         lp.onLoginHold,
		stopped:             lp.stopped,
		resumeHold:          lp.resumeHold,
	}
}

// logMergeDeferred records why a merge is waiting, naming the lock's owner when
// there is one. A non-empty dirty is the reason itself.
func logMergeDeferred(d deps.Deps, p iterationParams, dirty string) {
	reason := "merge lock held or conflict pending"
	if dirty != "" {
		reason = dirty
	} else if owner := mergeLockHolder(d, p); owner != "" {
		reason = "merge lock held by " + owner
	}
	p.logTicketEventReason(string(events.MergeDeferred), "", "", "", reason)
}

// mergeOne runs job's merge — cherry-pick (with conflict resolution if
// needed), mark done, cleanup — the same tail finishIteration ran inline
// before the merge-queue worker existed, now serialized by this worker's own
// single-goroutine-ness instead of featureMu.
func mergeOne(d deps.Deps, lp mergeQueueParams, job mergeJob) outcome {
	p := lp.iterationParamsFor(job)

	// The lock is shared with the human merge command, whose conflicted merge
	// exits still holding it. Never wait on it: pause as deferred, retry next tick.
	lockDir, err := mergeLockDirFor(d, p.ScratchDir, p.FeatureBranch)
	if err != nil {
		return outcome{ticket: job.ticket, err: err}
	}
	// The pre-pick HEAD lets a restart finish this merging if gx stops
	// after git does (see recoverInterruptedMerging).
	head, _ := d.RevParse(p.FeatureWorktree, "HEAD")
	// A marker whose pick a person aborted by hand holds the lock for nothing:
	// clear it, or every merging of the epic defers until a --abort.
	if inProgress, err := d.CherryPickInProgress(p.FeatureWorktree); err == nil && head != "" {
		if _, err := merge.ClearStaleMarker(lockDir, head, inProgress); err != nil {
			return outcome{ticket: job.ticket, err: fmt.Errorf("clearing stale merge marker: %w", err)}
		}
	}
	if err := merge.AcquireMergeLockAt(lockDir, p.FeatureBranch, job.ticket.Identifier, head); err != nil {
		if errors.Is(err, merge.ErrMergeLocked) {
			return outcome{ticket: job.ticket, mergeDeferred: true, holder: mergeLockHolder(d, p)}
		}
		return outcome{ticket: job.ticket, err: fmt.Errorf("taking merge lock: %w", err)}
	}
	defer merge.ReleaseMergeLock(lockDir)
	// Deferred after the release, so it runs before it and cannot drop the next
	// holder's mark.
	defer loginHeldMergeLocks.Delete(lockDir)
	p.onLoginHold = markLoginHeldMergeLock(lockDir, p.onLoginHold)

	mergedSHA, err := mergeCherryPick(d, p, job.base, job.branch, job.sessionID, job.pane)
	if err != nil {
		if errors.Is(err, errMergeDeferred) {
			o := outcome{ticket: job.ticket, mergeDeferred: true}
			if de, ok := errors.AsType[*mergeDeferredError](err); ok {
				o.holder, o.dirty = de.holder, de.dirty
			}
			return o
		}
		if errors.Is(err, errConflictResolutionUnresolved) {
			// Already paused paused (repair) on the conflict-resolution child
			// ticket (see errConflictResolutionUnresolved's doc comment);
			// the parent iteration ticket stays claimed, and its worktree/
			// tab/branch survive for a later orphaned-claim reconcile to
			// retry — not a failure of this merge itself.
			return outcome{ticket: job.ticket, pausedOnChild: true, childReason: err.Error(), pickKept: errors.Is(err, errConflictPickKept)}
		}
		var amb *merge.AmbiguousMergeError
		if errors.As(err, &amb) {
			// Paused, not failed: callers then see it via the pause check / the ticket.
			if _, perr := ticketops.PauseTicket(p.Sink, ticketops.PauseRequest{
				ScratchDir: p.ScratchDir, EpicName: p.FeatureBranch, Ticket: p.Ticket.Identifier, Path: p.Ticket.Path,
				Type: events.Paused, Kind: events.AmbiguousMerge, Reason: amb.Error(),
				Repair: schema.FaultState{Label: worktree.IterationLabel(p.FeatureBranch, p.Ticket.Identifier), Branch: job.branch, Worktree: job.path},
			}); perr != nil {
				return outcome{ticket: job.ticket, err: perr}
			}
			return outcome{ticket: job.ticket}
		}
		return outcome{ticket: job.ticket, err: err}
	}
	p.logTicketEventSHA(string(events.CherryPicked), job.pane, job.sessionID, job.path, "", mergedSHA)

	if err := markDoneStampingCloseMetadata(d, p, job.path, job.sessionID); err != nil {
		return outcome{ticket: job.ticket, err: fmt.Errorf("marking ticket done: %w", err)}
	}

	// MarkBuiltAwaitingMerge's iteration_status: finished was only ever a
	// transient signal for this worker's own eligibility scan — its job is
	// done the moment status: done is stamped above, so it's cleared here
	// rather than left stamped permanently on every merged ticket (unlike
	// the commitless path's own iteration_status: finished, which is an
	// agent's honest self-report worth keeping as a historical record, this
	// one is gx's own bookkeeping with nothing left to record once merged).
	if err := schema.ClearIterationStatus(job.ticket.Path); err != nil {
		return outcome{ticket: job.ticket, err: fmt.Errorf("clearing iteration_status after merging: %w", err)}
	}

	if err := finishCleanup(d, p.RepoDir, p.FeatureWorktree, job.path, job.branch, iterationSession(p, job.pane), true); err != nil {
		return outcome{ticket: job.ticket, err: err}
	}

	return outcome{ticket: job.ticket}
}
