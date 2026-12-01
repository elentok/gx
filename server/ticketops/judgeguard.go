package ticketops

import (
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
)

// Every write verb but Retry asks one of these before its first state change;
// Retry goes to Judges. A ticket that does not load is left to the verb to
// refuse.

func refuseJudgeRepair(epicPath, id string) error {
	_, t, err := repair.FindEpicTicket(epicPath, id)
	if err != nil {
		return nil
	}
	if msg := judgeRefusal(t.Path, epicTicketAddress(epicPath, id).String()); msg != "" {
		return &repair.RefusalError{Reason: repair.ReasonStatusRefused, Message: msg}
	}
	return nil
}

func refuseJudgeWrite(ref queue.TicketRef) (wire.QueueResult, bool) {
	msg := judgeRefusal(ref.Ticket.Path, ref.Addr.String())
	if msg == "" {
		return wire.QueueResult{}, false
	}
	return queue.Refusal(repair.ReasonStatusRefused, msg), true
}

func judgeRefusal(ticketPath, address string) string {
	t, err := schema.ParseTicket(ticketPath)
	if err != nil {
		return ""
	}
	return t.JudgeRefusal(address)
}
