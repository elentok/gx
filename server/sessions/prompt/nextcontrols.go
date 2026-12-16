package prompt

import (
	"fmt"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// nextControl is Edit, Cancel and Send now on a stored Next prompt. The take
// happens inside the session meta update, the lock the Idle edge also takes
// under, so exactly one of them gets the prompt. A Next prompt already taken
// for delivery is gone from the meta: the other callers find nothing and are
// refused, and nothing is sent twice.
func (p *Prompt) nextControl(req ops.NextPromptRequest) (wire.SessionResult, error) {
	dir, _, res, err := p.sessions.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	var (
		taken  *wire.NextPrompt
		reason string
		msg    string
		info   wire.SessionInfo
		meta   sessions.Meta
	)
	err = p.sessions.UpdateSessionMeta(dir, req.ID, func(m *sessions.Meta) bool {
		taken, reason, msg = takeNextFor(req.Op, m)
		info, meta = m.Info(), *m
		return taken != nil
	})
	if err != nil {
		return wire.SessionResult{}, err
	}
	if taken == nil {
		return sessions.Refusal(reason, msg), nil
	}
	switch req.Op {
	case ops.NextOpCancel:
		if err := p.images.DeleteImages(dir, taken.Images); err != nil {
			p.log.Warn("cancelling next prompt: deleting images", "session", req.ID, "err", err)
		}
	case ops.NextOpSendNow:
		p.SendNext(dir, req.ID, meta, taken)
	}
	return wire.SessionResult{Session: &info, Next: taken}, nil
}

// takeNextFor removes the Next prompt op acts on, or says why it cannot. Send
// now takes only a held one of a promptable session; the Idle edge sends a
// waiting one on its own. The caller holds the meta lock.
func takeNextFor(op string, m *sessions.Meta) (next *wire.NextPrompt, reason, msg string) {
	next = m.NextPrompt
	switch {
	case op != ops.NextOpEdit && op != ops.NextOpCancel && op != ops.NextOpSendNow:
		return nil, wire.ReasonSessionBadRequest, fmt.Sprintf("unknown Next prompt op %q", op)
	case next == nil:
		return nil, ops.ReasonNextNone, "there is no Next prompt: it was already sent, edited or cancelled"
	case op == ops.NextOpSendNow && !next.Held:
		return nil, ops.ReasonNextNotHeld, "the Next prompt is waiting for the turn to end and will send itself"
	case op == ops.NextOpSendNow && !m.Info().Status.Promptable():
		return nil, wire.ReasonSessionNotIdle, "the session is not ready for a prompt; the Next prompt stays"
	}
	m.NextPrompt = nil
	return next, "", ""
}
