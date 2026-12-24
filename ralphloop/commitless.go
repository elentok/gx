package ralphloop

import (
	"fmt"
	"os"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets/schema"
)

// PrepareCommitless gives a commitless one-off somewhere to run that is never
// the live checkout and leaves no branch. With a ref it is a detached worktree
// at that ref; with ref "" (a project without a VCS) it is scratchDir, created
// if missing and kept after the ticket ends. A Judge only reads its worktree, so
// it gets no dependency install.
func PrepareCommitless(d deps.Deps, o OneIteration, scratchDir, ref string) (IterationWorktree, error) {
	label := worktree.IterationLabel(o.Epic, o.Ticket.Identifier)
	if ref == "" {
		if err := os.MkdirAll(scratchDir, 0o755); err != nil {
			return IterationWorktree{}, fmt.Errorf("creating scratch directory: %w", err)
		}
		return IterationWorktree{Path: scratchDir, Label: label, keep: true}, nil
	}
	wtDir, err := d.WorktreeDir(o.RepoDir)
	if err != nil {
		return IterationWorktree{}, fmt.Errorf("resolving worktree directory for %q: %w", o.RepoDir, err)
	}
	path := worktree.IterationWorktreePath(wtDir, o.Epic, o.Ticket.Identifier)
	err = worktree.WithWorktreeLock(func() error { return d.AddDetachedWorktree(o.RepoDir, path, ref) })
	if err != nil {
		return IterationWorktree{}, fmt.Errorf("creating detached worktree at %s: %w", ref, err)
	}
	w := IterationWorktree{Path: path, Label: label, worktreeDir: wtDir}
	if o.Ticket.Type == string(schema.TypeJudge) {
		return w, nil
	}
	if err := installDepsIn(d, o, path, true); err != nil {
		return IterationWorktree{}, discardAfterInstallFailure(err, DiscardCommitless(d, o, w))
	}
	return w, nil
}

// ResumeCommitless rebuilds the handle PrepareCommitless made, for a server that
// restarted mid-iteration. scratchDir is "" for a detached worktree.
func ResumeCommitless(d deps.Deps, o OneIteration, scratchDir string) (IterationWorktree, error) {
	label := worktree.IterationLabel(o.Epic, o.Ticket.Identifier)
	if scratchDir != "" {
		return IterationWorktree{Path: scratchDir, Label: label, keep: true}, nil
	}
	wtDir, err := d.WorktreeDir(o.RepoDir)
	if err != nil {
		return IterationWorktree{}, fmt.Errorf("resolving worktree directory for %q: %w", o.RepoDir, err)
	}
	return IterationWorktree{Path: worktree.IterationWorktreePath(wtDir, o.Epic, o.Ticket.Identifier), Label: label, worktreeDir: wtDir}, nil
}

// DiscardCommitless takes back what PrepareCommitless made for a launch that
// failed. A scratch directory stays: nothing in it is the launch's to delete.
func DiscardCommitless(d deps.Deps, o OneIteration, w IterationWorktree) error {
	if w.keep {
		return nil
	}
	return finishCleanup(d, o.RepoDir, "", w.Path, "", agentrunner.Session{}, false)
}

// FinishCommitless settles a commitless one-off whose agent has gone idle: a
// detached worktree holding commits nothing else reaches pauses and stays, an
// agent that reported finished is marked done, a paused (answer) report pauses, and
// anything else pauses as a zero-commit finish. A finish takes the worktree
// away; an ask keeps it and stops only the session.
func FinishCommitless(d deps.Deps, o OneIteration, w IterationWorktree, pane string) (FinishOutcome, error) {
	p := iterationParams{
		RepoDir: o.RepoDir, FeatureBranch: o.Epic, Agent: o.Agent, Runner: runnerName(d), Label: w.Label,
		Ticket: o.Ticket, ScratchDir: o.ScratchDir, Sink: o.sink(), KeepAskedAgent: o.KeepAskedAgent,
	}
	sessionID := supervise.RecordLiveSession(d, w.Label, o.Ticket.Path)
	stranded, err := pauseStrandedCommits(d, p, w, pane, sessionID)
	if err != nil {
		return FinishOutcome{}, err
	}
	adopted, asked := false, false
	if !stranded {
		asked, err = adoptAskingReport(p, w.Path, pane, sessionID)
		adopted = asked
		if err == nil && !adopted {
			adopted, err = adoptCommitlessFinish(d, p, w.Path, pane, sessionID)
		}
	}
	if err != nil {
		return FinishOutcome{}, err
	}
	switch {
	case stranded:
	case asked && p.KeepAskedAgent:
	case asked:
		// The relaunch after the answer reuses the worktree as it is.
		if err := stopSession(d, p, pane); err != nil {
			return FinishOutcome{}, err
		}
	case !adopted:
		if _, err := p.pauseAsking(events.ZeroCommit, "no result reported", pane, sessionID, w.Path); err != nil {
			return FinishOutcome{}, fmt.Errorf("pausing ticket to ask: %w", err)
		}
	default:
		if err := cleanupCommitless(d, o, w, commitlessSession(w, pane)); err != nil {
			return FinishOutcome{}, err
		}
	}
	t, err := schema.ParseTicket(o.Ticket.Path)
	if err != nil {
		return FinishOutcome{}, fmt.Errorf("reading finished ticket: %w", err)
	}
	if t.Status == schema.StatusDone {
		return FinishOutcome{Merged: true}, nil
	}
	return pausedOutcome(o, t), nil
}

// pauseStrandedCommits pauses the ticket when w is a detached worktree whose HEAD
// carries commits nothing else reaches: removing it would leave them dangling,
// so the worktree stays until a person merges or drops them. A scratch directory
// has no commits to strand.
func pauseStrandedCommits(d deps.Deps, p iterationParams, w IterationWorktree, pane, sessionID string) (bool, error) {
	if w.keep {
		return false, nil
	}
	commits, err := d.UnreachableCommits(w.Path)
	if err != nil {
		return false, fmt.Errorf("listing commits on %s: %w", w.Path, err)
	}
	if len(commits) == 0 {
		return false, nil
	}
	reason := fmt.Sprintf("commitless ticket committed on its detached worktree %s; merge or drop: %s", w.Path, strings.Join(commits, "; "))
	if _, err := p.pauseAsking(events.StrandedCommits, reason, pane, sessionID, w.Path); err != nil {
		return false, fmt.Errorf("pausing ticket to ask: %w", err)
	}
	return true, nil
}

// commitlessSession is the live session of w's one-off, the zero Session when
// the iteration has no pane.
func commitlessSession(w IterationWorktree, pane string) agentrunner.Session {
	if pane == "" {
		return agentrunner.Session{}
	}
	return agentrunner.Session{Label: w.Label, ID: pane}
}

// CancelCommitless closes a commitless ticket whose report failed a finish check
// as cancelled with reason, and stops its agent. It never pauses the ticket.
func CancelCommitless(d deps.Deps, o OneIteration, w IterationWorktree, pane, reason string) (FinishOutcome, error) {
	if err := ticketops.CancelWithResolution(o.Ticket.Path, reason); err != nil {
		return FinishOutcome{}, fmt.Errorf("cancelling ticket %s: %w", o.Ticket.Identifier, err)
	}
	if err := cleanupCommitless(d, o, w, commitlessSession(w, pane)); err != nil {
		return FinishOutcome{}, err
	}
	return FinishOutcome{Cancelled: true, Reason: reason}, nil
}

// PauseFinishedCommitless settles a commitless ticket whose finished report
// pauses it for the Person instead of closing it: pause writes and announces the
// pause, then the worktree and agent go. Stranded commits pause on their own and
// keep the worktree.
func PauseFinishedCommitless(d deps.Deps, o OneIteration, w IterationWorktree, pane string, pause func() error) (FinishOutcome, error) {
	p := iterationParams{
		RepoDir: o.RepoDir, FeatureBranch: o.Epic, Agent: o.Agent, Runner: runnerName(d), Label: w.Label,
		Ticket: o.Ticket, ScratchDir: o.ScratchDir, Sink: o.sink(),
	}
	stranded, err := pauseStrandedCommits(d, p, w, pane, supervise.RecordLiveSession(d, w.Label, o.Ticket.Path))
	if err != nil {
		return FinishOutcome{}, err
	}
	if !stranded {
		if err := pause(); err != nil {
			return FinishOutcome{}, err
		}
		if err := cleanupCommitless(d, o, w, commitlessSession(w, pane)); err != nil {
			return FinishOutcome{}, err
		}
	}
	t, err := schema.ParseTicket(o.Ticket.Path)
	if err != nil {
		return FinishOutcome{}, fmt.Errorf("reading paused ticket: %w", err)
	}
	out := pausedOutcome(o, t)
	out.Announced = !stranded
	return out, nil
}

func cleanupCommitless(d deps.Deps, o OneIteration, w IterationWorktree, s agentrunner.Session) error {
	if !w.keep {
		return finishCleanup(d, o.RepoDir, "", w.Path, "", s, false)
	}
	if s == (agentrunner.Session{}) {
		return nil
	}
	if err := d.Runner.Stop(s); err != nil {
		return fmt.Errorf("stopping iteration session: %w", err)
	}
	return nil
}
