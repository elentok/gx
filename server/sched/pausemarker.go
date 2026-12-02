package sched

import (
	"errors"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// markedIterationReason is the iteration-error pause reason for err: the full
// text, prefixed with the marker of the typed cause when there is one, so Chat
// can word it plainly while the ticket file keeps the whole reason.
func markedIterationReason(err error, text string) string {
	var exists *git.WorktreeExistsError
	switch {
	case errors.As(err, &exists):
		return events.WorktreeExists.Reason(text)
	case errors.Is(err, agentrunner.ErrNotDelivered):
		return events.StallNudgeMarker.Reason(text)
	case errors.Is(err, agentrunner.ErrSessionDied):
		return events.SessionDiedMarker.Reason(text)
	}
	return text
}

// settleLoginRetries pauses the run of an agent that still fails on the login
// after every try. It reports false for any other error. A Judge is left to
// settleFailedJudge: it has no work to keep, so this is one more failed attempt.
func (l *Launcher) settleLoginRetries(rc runContext, addr tickets.Address, err error) bool {
	retries, ok := errors.AsType[*supervise.LoginRetriesError](err)
	if !ok || isJudge(rc.one.Ticket) {
		return false
	}
	if serr := rc.deps.Runner.Stop(rc.run.Session); serr != nil {
		l.Log.Warn("stop session after login retries", "ticket", rc.ticketAddr, "err", serr)
	}
	l.cleanupAgent(rc.deps.Runner, rc.run, rc.ticketAddr)
	// The reason is the error's own text: any wrapping names internal steps.
	if perr := l.Writer.PauseWithoutRecovery(rc.one.ScratchDir, addr, rc.one.Ticket.Path, events.BlockedPane, retries.Error(), rc.run); perr != nil {
		l.Log.Warn("pause after login retries", "ticket", rc.ticketAddr, "err", perr)
	}
	l.Events.Publish(wire.EventIterationPaused, rc.ticketAddr)
	return true
}
