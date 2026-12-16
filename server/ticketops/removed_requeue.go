package ticketops

import (
	"net/http"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
)

// retryResumeHandler is the resume a Person's Retry runs. Unlike a plain
// resume, it queues the ticket's epic again when a Person removed it. An
// investigator's retry queues nothing.
func retryResumeHandler(o *Ops, web bool) http.HandlerFunc {
	return repairWriteAs(web, func(req wire.RepairRequest, rc repairCtx) (wire.RepairResult, error) {
		ref, found, _ := o.d.Writer.FindTicket(req.Address)
		person := found && rc.investigator == "" && o.d.Queue != nil
		var res wire.RepairResult
		qres, err := queue.RequeueAround(o.d.Queue, ref.Root(), person, func() (wire.QueueResult, error) {
			var err error
			if res, err = o.repairResume(req, rc); err != nil || res.Refused {
				return wire.QueueResult{Refused: res.Refused}, err
			}
			if !person || !o.d.Queue.Removed(ref.Root()) {
				return wire.QueueResult{}, nil
			}
			// A prompt leaves the ticket paused: tell the investigation of the
			// failures the epic missed that this one is being handled.
			log, _, _ := runlog.ReadEvents(ref.ProjectDir, ref.Addr.Epic)
			ev := runlog.Event{Time: time.Now(), Type: string(events.RecoveryReplayed), Ticket: ref.Addr.ID, Address: ref.Addr.String()}
			for _, e := range log {
				if events.Type(e.Type) == events.Paused && e.Ticket == ref.Addr.ID {
					ev.Kind = e.Kind
				}
			}
			return wire.QueueResult{}, runlog.AppendEvent(ref.ProjectDir, ref.Addr.Epic, ev)
		})
		if qres.Refused && !res.Refused {
			return repairRefusal(&repair.RefusalError{Reason: qres.Reason, Message: qres.Message}), nil
		}
		return res, err
	})
}

// requeueJudgeRetry wraps a judge retry so a Person's retry queues a removed epic.
func requeueJudgeRetry(o *Ops, retry func(wire.QueueRequest) (wire.QueueResult, error)) func(wire.QueueRequest) (wire.QueueResult, error) {
	return func(req wire.QueueRequest) (wire.QueueResult, error) {
		ref, found, _ := o.d.Writer.FindTicket(req.Address)
		if !found || o.d.Queue == nil {
			return retry(req)
		}
		return queue.RequeueAround(o.d.Queue, ref.Root(), true, func() (wire.QueueResult, error) { return retry(req) })
	}
}
