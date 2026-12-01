package sched

import (
	"errors"
	"slices"
	"time"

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
// does not give the retry back, while a repair pause does.
func (l *Launcher) JudgeAttemptFailed(dir string, addr tickets.Address, ticketPath, reason string, run runs.Run) error {
	_, err := ticketlog.AppendLogFrom(ticketPath, func(evs []ticketlog.LogEvent) (ticketlog.LogEvent, error) {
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
		err = ticketlog.StartOver(ticketPath, time.Now(), "", "")
	}
	if err != nil {
		// A claimed ticket nobody works on is stuck, so a failed reopen pauses too.
		if !errors.Is(err, errJudgeRetrySpent) {
			l.Log.Warn("retry judge", "ticket", addr.String(), "err", err)
		}
		return l.Writer.Pause(dir, addr, ticketPath, events.RetryExhausted, reason, run)
	}
	if rerr := l.Index.Refresh(); rerr != nil {
		l.Log.Warn("refresh after judge retry", "ticket", addr.String(), "err", rerr)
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
	t, err := schema.ParseTicket(rc.one.Ticket.Path)
	if err != nil || t.Status != schema.StatusClaimed || t.IterationStatus == schema.IterationStatusFinished {
		return false
	}
	if !l.Guards.Merges.Begin() {
		return true
	}
	defer l.Guards.Merges.End()
	if err := rc.deps.Runner.Stop(rc.run.Session); err != nil {
		l.Log.Warn("stop failed judge", "ticket", rc.ticketAddr, "err", err)
	}
	l.cleanupAgent(rc.deps.Runner, rc.run, rc.ticketAddr)
	if err := rc.mode.Discard(rc.deps, rc.one, rc.wt); err != nil {
		l.Log.Warn("discard failed judge's worktree", "ticket", rc.ticketAddr, "err", err)
	}
	// Before the reopen: the claim loop may take the ticket again at once.
	l.Registry.Delete(rc.ticketAddr)
	reason := "the judge ended without a result"
	if waitErr != nil {
		reason = waitErr.Error()
	}
	if err := l.JudgeAttemptFailed(rc.one.ScratchDir, addr, rc.one.Ticket.Path, reason, rc.run); err != nil {
		l.Log.Warn("pause failed judge", "ticket", rc.ticketAddr, "err", err)
	}
	l.Events.Publish(wire.EventIterationFailed, rc.ticketAddr)
	return true
}
