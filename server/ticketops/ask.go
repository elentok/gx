package ticketops

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const askAuthorAgent = "agent"

// Ask records an agent's question: it appends one pause.question to the
// ticket's log and sets iteration_status asking. The body is validated
// strictly first, and any refusal writes nothing. It returns at once; pausing
// the ticket is a later step.
func (o *Ops) Ask(req wire.QueueRequest) (wire.QueueResult, error) {
	q, err := ticketlog.ParseQuestionStrict(req.Text)
	if err != nil {
		return queue.Refusal(wire.ReasonInvalidQuestion, err.Error()), nil
	}
	if strings.TrimSpace(q.Handoff) == "" {
		return queue.Refusal(wire.ReasonHandoffRequired, "a non-empty ## Handoff section is required"), nil
	}
	return o.d.Writer.ResolvedWrite(req, func(ref queue.TicketRef) (wire.QueueResult, error) {
		ev := ticketlog.LogEvent{
			Type:    ticketlog.EventPauseQuestion,
			By:      askAuthorAgent,
			Summary: q.Summary,
			Text:    q.Detail,
			Block:   ticketlog.QuestionBlock(req.Text),
			Handoff: q.Handoff,
		}
		// The pictures go on the event, so they are found before the append, but
		// their error waits until the key is known to be good.
		pictures, savePictures, pictureErr := mockapprovals.RemovalPictures(ref.ProjectDir, ref.Ticket.Path, q)
		ev.Pictures = pictures
		asked, err := ticketlog.AppendLogIf(ref.Ticket.Path, ev, func(events []ticketlog.LogEvent) error {
			if ticketlog.OpenQuestion(events) != nil {
				return errQuestionOpen
			}
			if err := checkAskKey(ref, q, events); err != nil {
				return err
			}
			if pictureErr != nil {
				return pictureErr
			}
			return savePictures()
		})
		if res, ok := askKeyRefusal(err); ok {
			return res, nil
		}
		if err == errQuestionOpen {
			return queue.Refusal(wire.ReasonQuestionOpen, ref.Addr.String()+" already has an open question"), nil
		}
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("ask %s: %w", ref.Addr, err)
		}
		err = schema.UpdateTicket(ref.Ticket.Path, func(t *schema.Ticket) {
			t.IterationStatus = schema.IterationStatusAsking
		})
		if err != nil {
			return wire.QueueResult{}, fmt.Errorf("ask %s: setting iteration_status: %w", ref.Addr, err)
		}
		o.d.Index.Rescan()
		return wire.QueueResult{Question: &asked}, nil
	})
}

var errQuestionOpen = fmt.Errorf("open question")
