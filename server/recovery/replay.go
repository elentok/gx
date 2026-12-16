package recovery

import (
	"maps"
	"slices"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// pendingFailure is a failure that recovery skipped on a removed epic and has
// not handled since. ticket is empty for an epic-level failure.
type pendingFailure struct {
	ticket   string
	pause    runlog.Event // the ticket's latest pause; zero for an epic-level failure
	deferred runlog.Event
}

// pendingFailures reads the skipped failures off a run log: a deferred record
// is pending until a later applied, escalated, proposed or replayed event of
// the same ticket, and a new pause starts the ticket over. Nothing but the log
// is read, so a restart loses nothing.
func pendingFailures(log []runlog.Event) []pendingFailure {
	pauses := map[string]runlog.Event{}
	live := map[string]pendingFailure{}
	for _, ev := range log {
		switch events.Type(ev.Type) {
		case events.Paused:
			pauses[ev.Ticket] = ev
			delete(live, ev.Ticket)
		case events.RecoveryDeferred:
			if pause, ok := pauses[ev.Ticket]; ok || ev.Ticket == "" {
				live[ev.Ticket] = pendingFailure{ticket: ev.Ticket, pause: pause, deferred: ev}
			}
		case events.RecoveryApplied, events.RecoveryEscalated, events.RecoveryProposed, events.RecoveryReplayed:
			delete(live, ev.Ticket)
		}
	}
	var out []pendingFailure
	for _, k := range slices.Sorted(maps.Keys(live)) {
		out = append(out, live[k])
	}
	return out
}

// HasPendingFailure reports whether one of the epic's tickets named in paused
// has a skipped failure waiting for a replay.
func (rec *Recovery) HasPendingFailure(projectDir, epic string, paused []string) bool {
	log, _, _ := runlog.ReadEvents(projectDir, epic)
	return slices.ContainsFunc(pendingFailures(log), func(p pendingFailure) bool {
		return p.ticket != "" && slices.Contains(paused, p.ticket)
	})
}

// Replay investigates the failures that root's removal made recovery skip, as
// each would have been at the time. It reports whether an epic-level failure was
// pending: the caller then has the scheduler detect the deadlock again.
//
// A failure is closed only by an outcome, so a removal that lands mid-replay
// leaves it pending for the next queueing.
func (rec *Recovery) Replay(root queue.RootRef) (epicLevel bool) {
	<-rec.d.Migrator.Done()
	if rec.d.Queue.Removed(root) {
		return false
	}
	projectDir, repo, err := rec.d.Projects.Of(root.Project)
	if err != nil {
		return false
	}
	log, _, _ := runlog.ReadEvents(projectDir, root.Epic)
	for _, p := range pendingFailures(log) {
		ref := queue.TicketRef{Addr: tickets.Address{Project: root.Project, Epic: root.Epic, ID: p.ticket}, ProjectDir: projectDir, Repo: repo}
		if p.ticket == "" {
			epicLevel = rec.markReplayed(ref, events.Kind(p.deferred.Kind), "")
			continue
		}
		rec.replayTicket(ref, p)
	}
	return epicLevel
}

// replayTicket plans and runs recovery for one pending ticket, in the caller's
// goroutine. It never goes through HoldPauseForRecovery: the pause notice went
// out when the failure happened.
func (rec *Recovery) replayTicket(ref queue.TicketRef, p pendingFailure) {
	address := ref.Addr.String()
	kind := events.Kind(p.pause.Kind)
	if !rec.stillPaused(address) {
		rec.markReplayed(ref, kind, p.pause.Reason)
		return
	}
	f := recovery.Failure{Address: address, Type: events.Paused, Kind: kind, Reason: p.pause.Reason}
	rec.replayMu.Lock()
	plan, ok := rec.planCatalog(f)
	switch {
	case !ok:
		rec.markReplayed(ref, kind, f.Reason)
	case plan.action == actionInvestigate && rec.removedEpic(ref):
		// Removed again: the deferred record stays pending.
	case plan.action == actionRunRule:
		// May wait for the Claude login, which must not hold the next replay.
		rec.d.Guards.GoSettle(func() {
			rec.recoverFrom(plan, f)
			rec.d.Events.Publish(wire.EventTicketChanged, address)
		})
	default:
		rec.recoverFrom(plan, f)
		if plan.action == actionNone {
			rec.markReplayed(ref, kind, f.Reason)
		}
	}
	rec.replayMu.Unlock()
	rec.d.Events.Publish(wire.EventTicketChanged, address)
}

// markReplayed records that a deferred failure has nothing left to do. A root
// removed again keeps its failure pending, so the record is not written.
func (rec *Recovery) markReplayed(ref queue.TicketRef, kind events.Kind, reason string) bool {
	if rec.removedEpic(ref) {
		return false
	}
	rec.appendRecoveryEvent(ref, recovery.Failure{Address: ref.Addr.String()}, runlog.Event{
		Type: string(events.RecoveryReplayed), Ticket: ref.Addr.ID, Kind: string(kind), Reason: reason,
	})
	return true
}
