package prompt

import (
	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

// answerQueuePermission answers a Queue agent's permission card through the
// ticket's permission answer, not through session keys: the agent stays
// read-only, and the answer needs no Enable typing. The card is re-read here
// and the dialog again by the runner, before any key is sent.
func (p *Prompt) answerQueuePermission(req wire.SessionAnswerRequest, source string) (wire.SessionResult, error) {
	dir, meta, res, err := p.sessions.ReadableSession(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	// The card id holds the turn, so it needs the same snapshot a chat read has.
	snap, err := p.snapshot(req.ID, dir, meta)
	if err != nil {
		return wire.SessionResult{}, err
	}
	card := findCard(p.sessionChat.Cards(dir, meta.ChatMeta(), snap), req)
	if card == nil {
		return sessions.Refusal(wire.ReasonStale, "the question moved on; review it first"), nil
	}
	choice := answerAt(req.Answers, 0).Choice
	if d := agentrunner.Decision(choice); d != agentrunner.DecisionAllow && d != agentrunner.DecisionDeny {
		return sessions.Refusal(wire.ReasonSessionBadRequest, "choose Approve or Deny"), nil
	}
	qr, err := p.AnswerPermission(wire.QueueRequest{
		Address: meta.RunTicket, Decision: choice, Source: source,
		RequestID: chat.PermissionRequestID(card.ID),
	})
	if err != nil {
		return wire.SessionResult{}, err
	}
	if qr.Refused {
		return sessions.Refusal(qr.Reason, qr.Message), nil
	}
	return wire.SessionResult{}, nil
}
