package sched

import (
	"errors"
	"slices"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

var errJudgeRetrySpent = errors.New("the judge's retry is spent")

// JudgeAttemptFailed handles a failed attempt of the Judge at addr, which no
// longer has a run: the first reopens the ticket without telling anyone, and
// the next pauses it. The ticket's log counts the attempts, so a server restart
// does not give the retry back, while a repair pause does. A ticket that is no
// longer claimed is left alone: a person cancelled it meanwhile.
func (l *Launcher) JudgeAttemptFailed(dir string, addr tickets.Address, ticketPath, reason string, run runs.Run) error {
	t, err := schema.ParseTicket(ticketPath)
	if err != nil {
		return err
	}
	if t.Status != schema.StatusClaimed {
		return nil
	}
	_, err = ticketlog.AppendLogFrom(ticketPath, func(evs []ticketlog.LogEvent) (ticketlog.LogEvent, error) {
		for _, ev := range slices.Backward(evs) {
			if ev.Type == ticketlog.EventPauseRepair {
				break
			}
			if ev.Type == ticketlog.EventJudgeAttemptFailed {
				return ticketlog.LogEvent{}, errJudgeRetrySpent
			}
		}
		clipped, _ := ticketlog.ClipLogText(reason)
		return ticketlog.LogEvent{Type: ticketlog.EventJudgeAttemptFailed, By: ticketlog.SourceGx, Reason: clipped}, nil
	})
	if err == nil {
		err = l.reopenJudge(addr, ticketPath)
	}
	if err != nil {
		// A claimed ticket nobody works on is stuck, so a failed reopen pauses too.
		if !errors.Is(err, errJudgeRetrySpent) {
			l.Log.Warn("retry judge", "ticket", addr.String(), "err", err)
		}
		return l.Writer.Pause(dir, addr, ticketPath, events.RetryExhausted, reason, run)
	}
	return nil
}

// reopenJudge puts the Judge ticket back in the queue, spending no attempt.
func (l *Launcher) reopenJudge(addr tickets.Address, ticketPath string) error {
	if err := ticketlog.StartOver(ticketPath, time.Now(), "", ""); err != nil {
		return err
	}
	if err := l.Index.Refresh(); err != nil {
		l.Log.Warn("refresh after judge reopen", "ticket", addr.String(), "err", err)
	}
	l.Events.Publish(wire.EventTicketChanged, addr.String())
	return nil
}

// settleFailedJudge ends a Judge's run that saved no result as a failed attempt.
// It reports whether it took the run, whose registry entry the caller then
// leaves alone: it is gone, belongs to the next attempt, or waits for the next
// server. A ticket a person paused or cancelled is not taken.
func (l *Launcher) settleFailedJudge(rc runContext, addr tickets.Address, waitErr error) bool {
	if !isJudge(rc.one.Ticket) {
		return false
	}
	// First: a stopping server touches no Judge, not even one whose ticket the
	// next server has already reopened.
	if !l.Guards.Merges.Begin("") {
		return true
	}
	defer l.Guards.Merges.End("")
	t, err := schema.ParseTicket(rc.one.Ticket.Path)
	if err != nil || t.Status != schema.StatusClaimed || t.IterationStatus == schema.IterationStatusFinished {
		return false
	}
	l.takeDown(rc)
	reason := "the judge ended without a result"
	if waitErr != nil {
		reason = waitErr.Error()
	}
	l.failEndedJudge(rc, addr, reason)
	return true
}

// settleStoppedJudge ends the run of a Judge gx stopped on purpose: a process
// storm is a failed attempt, the budget hard limit only reopens it. A ticket a
// person paused or cancelled loses its agent only. It reports false, touching
// nothing, for a Judge that reported finished, which settles as usual. Else the
// caller leaves the registry entry alone, as after settleFailedJudge.
func (l *Launcher) settleStoppedJudge(rc runContext, addr tickets.Address) (taken bool) {
	t, parseErr := schema.ParseTicket(rc.one.Ticket.Path)
	claimed := parseErr == nil && t.Status == schema.StatusClaimed
	if claimed && t.IterationStatus == schema.IterationStatusFinished {
		return false
	}
	if !l.Guards.Merges.Begin("") {
		return true
	}
	defer l.Guards.Merges.End("")
	// Read before the take-down, which drops the mark with the registry entry.
	stop, _, _ := l.Registry.ClaimStop(rc.ticketAddr)
	// The stopping caller may still be closing the round; the reopen must not
	// come first.
	if err := ticketlog.EndOpenRound(rc.one.Ticket.Path, ticketlog.SourceGx, ticketlog.HowAuto, stop.CloseReason); err != nil {
		l.Log.Warn("close stopped judge's round", "ticket", rc.ticketAddr, "err", err)
	}
	l.takeDown(rc)
	if !claimed {
		l.Registry.Delete(rc.ticketAddr)
		return true
	}
	if stop.Kind != events.BudgetKilled {
		l.failEndedJudge(rc, addr, stop.Reason)
		return true
	}
	if err := l.reopenJudge(addr, rc.one.Ticket.Path); err != nil {
		l.Log.Warn("reopen budget-stopped judge", "ticket", rc.ticketAddr, "err", err)
	}
	l.Registry.Delete(rc.ticketAddr)
	l.Events.Publish(wire.EventTicketChanged, rc.ticketAddr)
	return true
}

// noLongerWanted reports a ticket taken from its launch: cancelled, or a Judge
// no longer claimed. An unreadable ticket is not.
func noLongerWanted(ticketPath string) bool {
	t, err := schema.ParseTicket(ticketPath)
	return err == nil && (t.Status == schema.StatusCancelled || t.Type == schema.TypeJudge && t.Status != schema.StatusClaimed)
}

// takeDown removes the agent and branchless worktree of a run. The caller
// deletes the registry entry, after any reopen: a Judge holds its slot until it
// is queued again, or the next Judge takes the slot and the retry waits.
func (l *Launcher) takeDown(rc runContext) {
	if err := rc.deps.Runner.Stop(rc.run.Session); err != nil && !errors.Is(err, agentrunner.ErrNotFound) {
		l.Log.Warn("stop withdrawn agent", "ticket", rc.ticketAddr, "err", err)
	}
	l.cleanupAgent(rc.deps.Runner, rc.run, rc.ticketAddr)
	if err := rc.mode.DiscardBranchless(rc.deps, rc.one, rc.wt); err != nil {
		l.Log.Warn("discard withdrawn worktree", "ticket", rc.ticketAddr, "err", err)
	}
}

// failEndedJudge counts the attempt of a stopped run, then frees its slot.
func (l *Launcher) failEndedJudge(rc runContext, addr tickets.Address, reason string) {
	if err := l.JudgeAttemptFailed(rc.one.ScratchDir, addr, rc.one.Ticket.Path, reason, rc.run); err != nil {
		l.Log.Warn("pause failed judge", "ticket", rc.ticketAddr, "err", err)
	}
	l.Registry.Delete(rc.ticketAddr)
	l.Events.Publish(wire.EventIterationFailed, rc.ticketAddr)
}
