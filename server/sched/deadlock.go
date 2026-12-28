package sched

import (
	"slices"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/tickets"
)

// ForgetDeadlock makes the next claim pass detect root's deadlock again.
func (s *Scheduler) ForgetDeadlock(root queue.RootRef) { s.deadlocks.Leave(root) }

// CheckDeadlock logs deadlocked when root's epic enters deadlock and starts its
// recovery; it forgets the deadlock once the epic can move again.
func (s *Scheduler) CheckDeadlock(root queue.RootRef, projectDir string, e tickets.Epic) {
	kind, stuck := epics.DeadlockKind(e)
	if !stuck || s.Registry.CountRoot(root.String()) > 0 {
		s.deadlocks.Leave(root)
		return
	}
	if !s.deadlocks.Enter(root) {
		return
	}
	if kind == events.AllPaused && s.Recovery.HasPendingFailure(projectDir, root.Epic, epics.PausedIDs(e)) {
		// A queue write kicked this pass before the replay forked its investigations: look again later.
		s.deadlocks.Leave(root)
		return
	}
	reason := epics.DeadlockReason(root, e, kind)
	if kind == events.AllPaused && e.AllAwaitAnswer(epics.PausedTickets(e)) {
		ev := runlog.Event{Type: string(events.WaitingForAnswer), Reason: reason}
		if err := runlog.AppendEvent(projectDir, root.Epic, ev); err != nil {
			s.Log.Warn("cannot record waiting-for-answer", "root", root, "err", err)
		}
		return
	}
	ev := runlog.Event{Type: string(events.Deadlocked), Kind: string(kind), Reason: reason}
	if err := runlog.AppendEvent(projectDir, root.Epic, ev); err != nil {
		s.Log.Warn("cannot record deadlock", "root", root, "err", err)
	}
	// A paused judge already had its retry, so a root held only by judges is a
	// person's to clear.
	notJudge := func(t tickets.Ticket) bool { return !isJudge(t) }
	if kind == events.AllPaused && !slices.ContainsFunc(epics.PausedTickets(e), notJudge) {
		return
	}
	s.Recovery.RecoverAsync(recovery.Failure{Address: root.String(), Type: events.Deadlocked, Kind: kind, Reason: reason})
}
