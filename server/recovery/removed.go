package recovery

import (
	"errors"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/queue"
)

// errEpicRemoved ends an investigation that a removal overtook: not a failure.
var errEpicRemoved = errors.New("epic removed from the queue")

// removedEpic reports whether a Person removed ref's epic from the queue.
func (rec *Recovery) removedEpic(ref queue.TicketRef) bool {
	return rec.d.Queue.Removed(queue.RootRef{Project: ref.Addr.Project, Epic: ref.Addr.Epic})
}

// recordDeferred notes an investigation skipped on a removed epic, so a later
// queueing of the epic can run it.
func (rec *Recovery) recordDeferred(ref queue.TicketRef, f recovery.Failure) {
	rec.appendRecoveryEvent(ref, f, runlog.Event{
		Type: string(events.RecoveryDeferred), Ticket: ref.Addr.ID, Kind: string(f.Kind), Reason: f.Reason,
	})
}

// planRecovery reports the recovery a failure would get, if any. An
// investigation on a removed epic is not started: it is recorded and the
// failure is announced as one with no recovery.
func (rec *Recovery) planRecovery(f recovery.Failure) (recoveryPlan, bool) {
	plan, ok := rec.planCatalog(f)
	if ok && plan.action == actionInvestigate && rec.removedEpic(plan.ref) {
		rec.recordDeferred(plan.ref, f)
		// A queue add can land between the check and the record, with nothing left to replay it.
		if !rec.removedEpic(plan.ref) {
			rec.d.Host.Requeued(queue.RootOf(plan.ref.Addr))
		}
		return recoveryPlan{}, false
	}
	return plan, ok
}
