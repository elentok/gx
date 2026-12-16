package ticketwrite

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/disk"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// refuseOver refuses a done ticket and a finished one-off. A cancelled epic
// ticket passes: a person may start it again.
func refuseOver(ref queue.TicketRef) (wire.QueueResult, bool) {
	switch {
	case ref.Ticket.Status == string(schema.StatusDone):
		return queue.Refusal(wire.ReasonTicketDone, ref.Addr.String()+" is done"), true
	case oneoff.IsFinishedOneOff(ref.Ticket.FilePath(), ref.Ticket.Status):
		return queue.Refusal(wire.ReasonTicketDone, ref.Addr.String()+" is finished"), true
	}
	return wire.QueueResult{}, false
}

// PauseRequest pauses a ticket with a person's one-line reason. It refuses a
// running, done, already paused or map-epic ticket.
func (w *Writer) PauseRequest(req wire.QueueRequest) (wire.QueueResult, error) {
	reason := strings.TrimSpace(req.PauseReason)
	if reason == "" {
		return queue.Refusal(wire.ReasonReasonRequired, "a one-line reason is required"), nil
	}
	return w.TicketWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		if res, refused := refuseOver(ref); refused {
			return res, nil
		}
		switch schema.Status(ref.Ticket.Status) {
		case schema.StatusPaused, schema.StatusLegacyAnswer, schema.StatusLegacyRepair:
			return queue.Refusal(wire.ReasonAlreadyPaused, ref.Addr.String()+" is already paused"), nil
		}
		if ref.Epic.IsMap {
			return queue.Refusal(wire.ReasonMapEpic, ref.Addr.String()+" is in a map epic; its tickets are resolved by hand, not scheduled"), nil
		}
		if ref.Epic.IsBacklog {
			return queue.Refusal(wire.ReasonBacklogEpic, ref.Addr.String()+" is in a backlog; its tickets are follow-ups, not scheduled"), nil
		}
		if ref.Epic.IsInitiative {
			return queue.Refusal(wire.ReasonInitiativeEpic, ref.Addr.String()+" is in an Initiative; it holds a plan and no scheduled work"), nil
		}
		run, _ := w.d.Registry.Tracked(ref.Addr.String())
		if err := w.Pause(ref.ProjectDir, ref.Addr, ref.Ticket.Path, events.Manual, reason, run.Run); err != nil {
			return wire.QueueResult{}, fmt.Errorf("pause %s: %w", ref.Addr, err)
		}
		return wire.QueueResult{}, nil
	})
}

// Relaunch starts a fresh iteration of a ticket outside the queue order,
// under the harness the resolver picks for it. An idle or done
// leftover pane is left to the launch, which closes a stale label holder. A
// person's relaunch logs human-relaunch, which resets the recovery budget. A
// late finish is adopted instead, with no launch.
func (w *Writer) Relaunch(req wire.QueueRequest, qc queue.Ctx) (wire.QueueResult, error) {
	h := w.d.Host
	return w.TicketWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		if res, refused := refuseOver(ref); refused {
			return res, nil
		}
		person := qc.Actor == "" && qc.Investigator == ""
		// A failed launch still queues the removed epic, so its error travels
		// outside RequeueAround, which requeues only after a clean act.
		var launchErr error
		res, err := queue.RequeueAround(h.Queue(), ref.Root(), person, func() (wire.QueueResult, error) {
			return w.relaunch(req, qc, ref, &launchErr)
		})
		if launchErr != nil {
			return wire.QueueResult{}, launchErr
		}
		return res, err
	})
}

// relaunch is Relaunch after the requeue refusal check. A launch failure goes
// to launchErr and is not returned.
func (w *Writer) relaunch(req wire.QueueRequest, qc queue.Ctx, ref queue.TicketRef, launchErr *error) (wire.QueueResult, error) {
	h := w.d.Host
	var applied *recovery.Failure
	if qc.Investigator != "" {
		f, res, ok := h.InvestigateRetryFailure(qc, ref)
		if !ok {
			return res, nil
		}
		applied = &f
		qc.Actor = recovery.ActorInvestigate
	}
	if req.State != "" {
		stale, err := PauseStale(ref.Ticket.Path, req.State)
		if err != nil {
			return wire.QueueResult{}, err
		}
		if stale {
			return queue.Refusal(wire.ReasonStale, "the pause changed; review the current one"), nil
		}
	}
	if h.AdoptFirst(ref.ProjectDir, ref.Addr, ref.Ticket.Path) {
		return wire.QueueResult{}, nil
	}
	agent := w.d.Harness.ResolveTicket(ref.Addr, ref.Ticket).Harness
	if res, refused := h.BudgetRefusal(); refused {
		return res, nil
	}
	if qc.Actor != "" {
		if v, held := h.UsageGate(agent, time.Now()); held {
			return queue.Refusal(wire.ReasonUsageLimit, v), nil
		}
	}
	if d, held := h.FreshHeldDisk(ref.Addr.Project); held {
		return queue.Refusal(wire.ReasonDiskLow, disk.LowReason(d)), nil
	}
	// A holder that never answers can't be attached to, so the retry replaces it.
	if _, _, err := h.SettleLive([]tickets.Address{ref.Addr}, true, wire.ReasonAgentWorking, isSilent); err != nil {
		return wire.QueueResult{}, err
	}
	if res, refused, err := h.SettleLive([]tickets.Address{ref.Addr}, req.Stop, wire.ReasonAgentWorking, isWorking); refused || err != nil {
		return res, err
	}
	source := req.Source
	if qc.Actor != "" {
		source = ticketlog.SourceGx
	}
	if err := ticketlog.EndOpenRound(ref.Ticket.Path, source, ticketlog.HowRelaunch, ticketops.CloseRelaunch); err != nil {
		return wire.QueueResult{}, fmt.Errorf("end pause round of %s: %w", ref.Addr, err)
	}
	if qc.Actor == "" {
		if err := h.CancelInvestigateChild(ref, req.Source); err != nil {
			return wire.QueueResult{}, err
		}
		err := runlog.AppendEvent(ref.ProjectDir, ref.Addr.Epic, runlog.Event{
			Time: time.Now(), Type: string(events.HumanRelaunch), Ticket: ref.Addr.ID, Address: ref.Addr.String(),
		})
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("logging relaunch of %s: %w", ref.Addr, err)
		}
	}
	epics, err := tickets.LoadResolved(ref.Addr.Project, ref.ProjectDir)
	if err != nil {
		return wire.QueueResult{}, err
	}
	// The requeue after the claim keeps the replay of a removed epic's missed
	// failures from meeting this ticket, also when the launch failed.
	if _, err := h.ClaimAndLaunch(ref.Root(), ref.Addr, ref.Ticket, ref.Repo, agent, epics); err != nil {
		*launchErr = err
		return wire.QueueResult{}, nil
	}
	if applied != nil {
		h.AppendRecoveryApplied(ref, *applied, qc.Investigator)
	}
	return wire.QueueResult{}, nil
}

// isWorking is a session not idle or done; an unknown state counts as working,
// so it is never killed without --stop.
// isSilent is a session whose holder is alive but did not answer the status probe.
func isSilent(r agentrunner.Runner, sess agentrunner.Session) bool {
	_, err := r.Status(sess)
	return errors.Is(err, holder.ErrHolderUnreachable)
}

func isWorking(r agentrunner.Runner, sess agentrunner.Session) bool {
	st, err := r.Status(sess)
	return err != nil || !st.Waiting()
}
