package recovery

import (
	"fmt"

	"github.com/elentok/gx/ralphloop/ticketops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

// NoAnswerNote tells a relaunched agent that its latest question was closed by
// a resume with no answer, and what to do instead. It is "" for any other
// ticket, including a resumed pause gx raised itself: the agent never asked it.
// Without the note the agent picks an option itself.
func NoAnswerNote(t tickets.Ticket) string {
	evs, err := ticketlog.ReadLog(t.Path)
	if err != nil {
		return ""
	}
	rounds := ticketlog.Rounds(evs)
	if len(rounds) == 0 {
		return ""
	}
	last := rounds[len(rounds)-1]
	if last.Question.By != "agent" || last.End == nil || last.End.Type != ticketlog.EventPauseClosed || last.End.Reason != ticketops.CloseResumed {
		return ""
	}
	q := ticketlog.QuestionOfEvent(last.Question)
	note := fmt.Sprintf("Your last question (%q) got no answer: the ticket was resumed without one. ", q.Summary)
	if q.Recommended == "" {
		return note + "It has no recommended option, so do not decide it yourself: ask again with `gx tickets ask`."
	}
	return note + fmt.Sprintf("Take the recommended option %s as the default.", recommendedLabel(q))
}

// recommendedLabel is the recommended id, with what it means when the question says.
func recommendedLabel(q ticketlog.Question) string {
	var meaning string
	switch q.Recommended {
	case "yes":
		meaning = q.Yes
	case "no":
		meaning = q.No
	}
	for _, o := range q.Options {
		if o.ID == q.Recommended {
			meaning = o.Label
		}
	}
	if meaning == "" {
		return "`" + q.Recommended + "`"
	}
	return fmt.Sprintf("`%s` (%s)", q.Recommended, meaning)
}
