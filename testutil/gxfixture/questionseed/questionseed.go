// Package questionseed seeds a paused ticket's question log: earlier answered
// rounds and the open question, as an agent's `gx tickets ask` writes them.
package questionseed

import (
	"errors"
	"fmt"
	"os"

	"github.com/elentok/gx/tickets/ticketlog"
)

// Replacement is the question `gxfixture replace-question` asks. It offers a
// choice, so a page that wrongly keeps an earlier pick has one to show.
var Replacement = Question{
	Summary: "Should the replaced question keep the old layout or take the new one?",
	Text:    "The agent changed its mind while the page was open.",
	Block:   "type: options\noptions:\n  - id: a\n    label: Keep the old layout\n  - id: b\n    label: Take the new layout\n",
	Handoff: "I answered the old question and asked this one instead.",
}

// Question is the open question of a paused ticket, with its earlier rounds.
type Question struct {
	// Handoff is required: without it the fixture dies at start with
	// "pause.question by agent needs a handoff".
	Summary, Text, Block, Handoff string
	Earlier                       []Round
	// Pictures are only referenced here: the scenario writes the files.
	Pictures *ticketlog.QuestionPictures
}

// Round is one answered round. Choice answers a choice question; Reply answers a
// text one. Note rides on the answer.
type Round struct {
	// Handoff is required, like Question.Handoff: earlier rounds go through the same check.
	Summary, Text, Block, Handoff string
	Choice, Reply, Note           string
}

// Seed appends each earlier round (a question, then its answer) and last the
// open question to the ticket's log. The ticket file stays as it was written.
func Seed(ticketPath string, q Question) error {
	for _, r := range q.Earlier {
		ask, err := ticketlog.AppendLog(ticketPath, question(r.Summary, r.Text, r.Block, r.Handoff))
		if err != nil {
			return err
		}
		if err := answer(ticketPath, ask.Seq, r); err != nil {
			return err
		}
	}
	open := question(q.Summary, q.Text, q.Block, q.Handoff)
	open.Pictures = q.Pictures
	_, err := ticketlog.AppendLog(ticketPath, open)
	return err
}

// Replace answers the ticket's open question and asks next in its place. It
// also adds a note to the ticket file: the server publishes a change only when
// that file's bytes differ, never for the log alone. It writes nothing when no
// question is open.
func Replace(ticketPath string, next Question) error {
	events, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return err
	}
	open := ticketlog.OpenQuestion(events)
	if open == nil {
		return fmt.Errorf("%s has no open question to replace", ticketPath)
	}
	if err := answer(ticketPath, open.Seq, Round{Reply: "Replaced by the fixture."}); err != nil {
		return err
	}
	if err := Seed(ticketPath, next); err != nil {
		return err
	}
	f, err := os.OpenFile(ticketPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString("\nQuestion replaced by gxfixture.\n")
	return errors.Join(err, f.Close())
}

func answer(ticketPath string, seq int, r Round) error {
	ans := ticketlog.LogEvent{
		Type: ticketlog.EventPauseAnswer, Source: ticketlog.SourceWeb, How: ticketlog.HowAnswer,
		Question: seq, Choice: r.Choice, Note: r.Note,
	}
	if r.Choice == "" {
		ans.Text = r.Reply
	}
	_, err := ticketlog.AppendLog(ticketPath, ans)
	return err
}

func question(summary, text, block, handoff string) ticketlog.LogEvent {
	return ticketlog.LogEvent{
		Type: ticketlog.EventPauseQuestion, By: "agent",
		Summary: summary, Text: text, Block: block, Handoff: handoff,
	}
}
