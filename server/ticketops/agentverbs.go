package ticketops

import (
	"errors"
	"fmt"
	"strings"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/ticketlog"
)

// agentVerb resolves a ticket to the runner session of its live iteration, so
// prompt, interrupt and answer reach the agent whichever runner hosts it.
func (o *Ops) agentVerb(req wire.QueueRequest, do func(agentrunner.Runner, agentrunner.Session) (wire.QueueResult, error)) (wire.QueueResult, error) {
	return o.d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		runner, sess, ok, err := o.d.Harness.LiveSession(ref.Addr)
		if err != nil {
			return wire.QueueResult{}, err
		}
		if !ok {
			return queue.Refusal(wire.ReasonIterationNotLive, "no live iteration for "+ref.Addr.String()), nil
		}
		return do(runner, sess)
	})
}

func (o *Ops) AgentPrompt(req wire.QueueRequest) (wire.QueueResult, error) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return queue.Refusal(wire.ReasonTextRequired, "text to send is required"), nil
	}
	return o.agentVerb(req, func(r agentrunner.Runner, sess agentrunner.Session) (wire.QueueResult, error) {
		err := r.Prompt(sess, text)
		if errors.Is(err, agentrunner.ErrNotReady) {
			return queue.Refusal(wire.ReasonAgentNotReady, err.Error()), nil
		}
		return wire.QueueResult{}, err
	})
}

func (o *Ops) AgentInterrupt(req wire.QueueRequest) (wire.QueueResult, error) {
	return o.agentVerb(req, func(r agentrunner.Runner, sess agentrunner.Session) (wire.QueueResult, error) {
		err := r.Interrupt(sess)
		if errors.Is(err, agentrunner.ErrNotReady) {
			return queue.Refusal(wire.ReasonAgentNotReady, err.Error()), nil
		}
		return wire.QueueResult{}, err
	})
}

// AgentAnswer allows or denies the permission request a live agent waits on.
// With a request ID the open request must be that one and approvable; without
// one (the TUI and CLI) whatever is open is answered. A decision that reached
// the agent is logged as pause.permission; a refusal logs nothing.
func (o *Ops) AgentAnswer(req wire.QueueRequest) (wire.QueueResult, error) {
	decision := agentrunner.Decision(req.Decision)
	if decision != agentrunner.DecisionAllow && decision != agentrunner.DecisionDeny {
		return queue.Refusal(wire.ReasonBadDecision, "decision must be allow or deny"), nil
	}
	return o.d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		if res, refused := refuseJudgeWrite(ref); refused {
			return res, nil
		}
		runner, sess, ok, err := o.d.Harness.LiveSession(ref.Addr)
		if err != nil {
			return wire.QueueResult{}, err
		}
		if !ok {
			if req.RequestID != "" {
				return queue.Refusal(wire.ReasonAgentGone, "the agent is gone; a lost prompt cannot be resumed"), nil
			}
			return queue.Refusal(wire.ReasonIterationNotLive, "no live iteration for "+ref.Addr.String()), nil
		}
		answer := agentrunner.Answer{Decision: decision, RequestID: req.RequestID}
		var note string
		if decision == agentrunner.DecisionDeny {
			note, _ = ticketlog.ClipLogText(req.Text)
			answer.Text = note
		}
		st, statusErr := runner.Status(sess)
		if req.RequestID != "" {
			if res, refused := checkOpenRequest(st, statusErr, req.RequestID); refused {
				return res, nil
			}
		}
		if err := runner.Answer(sess, answer); err != nil {
			return answerRefusal(err)
		}
		ev := ticketlog.LogEvent{Type: ticketlog.EventPausePermission, Decision: req.Decision, Source: req.Source, Note: note}
		if statusErr == nil {
			ev.Shown = permissionShown(st.Pending)
		}
		if _, err := ticketlog.AppendLog(ref.Ticket.Path, ev); err != nil {
			return wire.QueueResult{}, fmt.Errorf("log permission for %s: %w", ref.Addr, err)
		}
		if err := o.d.Writer.LeaveBlocked(ref.Addr.String()); err != nil {
			return wire.QueueResult{}, err
		}
		// The prompt is gone, so open pages re-read the detail and the snapshot.
		o.d.Events.Publish(wire.EventTicketChanged, ref.Addr.String())
		o.d.Events.Publish(wire.EventSessionChanged, queue.AgentID(ref.Addr.String()))
		return wire.QueueResult{}, nil
	})
}

// AgentAnswerWeb is AgentAnswer for the web mux: the person answered a card, so
// the request must name the prompt they saw.
func (o *Ops) AgentAnswerWeb(req wire.QueueRequest) (wire.QueueResult, error) {
	if req.RequestID == "" {
		return queue.Refusal(wire.ReasonRequestIDRequired, "a request ID is required; review the current prompt"), nil
	}
	return o.AgentAnswer(req)
}

// checkOpenRequest refuses an agent that is not blocked, or one whose open
// request is another or not approvable. A blocked agent with no Pending passes:
// the runner reads its screen, which still lets Deny cancel a dialog that may
// not be approved.
func checkOpenRequest(st agentrunner.Status, statusErr error, id string) (wire.QueueResult, bool) {
	switch {
	case errors.Is(statusErr, agentrunner.ErrNotFound), errors.Is(statusErr, agentrunner.ErrSessionDied):
		return queue.Refusal(wire.ReasonAgentGone, statusErr.Error()), true
	case statusErr != nil:
		return queue.Refusal(wire.ReasonNotBlocked, statusErr.Error()), true
	case st.State != agentrunner.StateBlocked:
		return queue.Refusal(wire.ReasonNotBlocked, "the agent is not waiting on a request"), true
	case st.Pending == nil:
		return wire.QueueResult{}, false
	case st.Pending.ID != id:
		return queue.Refusal(wire.ReasonRequestChanged, "the open request is not "+id), true
	case st.Pending.NotApprovable:
		return queue.Refusal(wire.ReasonNotApprovable, st.Pending.Tool+" needs a real answer, not an approval"), true
	}
	return wire.QueueResult{}, false
}

// answerRefusal maps a runner's Answer error to its refusal; others are errors.
func answerRefusal(err error) (wire.QueueResult, error) {
	switch {
	case errors.Is(err, agentrunner.ErrRequestMismatch):
		return queue.Refusal(wire.ReasonRequestChanged, err.Error()), nil
	case errors.Is(err, agentrunner.ErrNotFound), errors.Is(err, agentrunner.ErrSessionDied):
		return queue.Refusal(wire.ReasonAgentGone, err.Error()), nil
	case errors.Is(err, agentrunner.ErrNotDelivered):
		return queue.Refusal(wire.ReasonNotDelivered, err.Error()), nil
	case errors.Is(err, agentrunner.ErrNotReady):
		return queue.Refusal(wire.ReasonNotBlocked, "the agent is not waiting on a request"), nil
	case errors.Is(err, agentrunner.ErrInvalidDecision):
		return queue.Refusal(wire.ReasonBadDecision, "not a permission prompt; deny cancels it"), nil
	case errors.Is(err, holder.ErrNotApprovable):
		return queue.Refusal(wire.ReasonNotApprovable, "gx cannot approve this dialog; answer it on the agent's screen"), nil
	}
	return wire.QueueResult{}, err
}

// permissionShown is what the person saw of p, each text capped for the log.
func permissionShown(p *agentrunner.Pending) *ticketlog.PermissionShown {
	if p == nil {
		return nil
	}
	input, inputCut := ticketlog.ClipLogText(string(p.Input))
	desc, descCut := ticketlog.ClipLogText(p.Description)
	return &ticketlog.PermissionShown{RequestID: p.ID, Tool: p.Tool, Input: input, Description: desc, Truncated: inputCut || descCut}
}
