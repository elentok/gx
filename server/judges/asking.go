package judges

import (
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Asking is a follow-up that waits for the person's answer to its Judge's question.
type Asking struct {
	FollowUp tickets.Address
	// Judge is the follow-up's current judge, the one that asked.
	Judge string
	// Question is the text of the question asked.
	Question string
}

// AskingIn lists the follow-ups of project's epics that wait for an answer. It
// reads each follow-up's file, as the loaded epics may be older than the last
// judge's write. A file it cannot read is left out.
func AskingIn(project string, epics []tickets.Epic) []Asking {
	var out []Asking
	for _, e := range epics {
		if e.Name != tickets.FollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			tk, err := schema.ParseTicket(t.FilePath())
			if err != nil || tk.JudgeState != schema.JudgeStateAsking || tk.JudgeResult != schema.JudgeResultQuestion || tk.CurrentJudge == "" {
				continue
			}
			events, err := ticketlog.ReadLog(t.FilePath())
			if err != nil {
				continue
			}
			asked, ok := LastQuestion(events)
			if !ok {
				continue
			}
			out = append(out, Asking{
				FollowUp: tickets.Address{Project: project, Epic: e.Name, ID: t.DisplayNumber()},
				Judge:    tk.CurrentJudge, Question: asked.Question.Text,
			})
		}
	}
	return out
}
