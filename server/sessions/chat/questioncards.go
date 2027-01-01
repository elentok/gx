package chat

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/ticketlog"
)

// CardSlot is one place a Question card can come from, in the order the
// builder shows them: the live blockers first (permission or plan, Claude
// dialog, Codex question), then a ticket ask, then a printed round.
type CardSlot int

const (
	SlotLiveBlocker CardSlot = iota
	SlotClaudeDialog
	SlotCodexQuestion
	SlotTicketAsk
	SlotRound
)

// isLiveBlocker: while such a slot has a card, it is the only card listed.
func (s CardSlot) isLiveBlocker() bool {
	return s == SlotLiveBlocker || s == SlotClaudeDialog || s == SlotCodexQuestion
}

// slotApplies gates the slots that depend on the session, not only its class:
// the Claude dialog slot is for a Claude chat with no ticket, or a Fix agent
// (which may carry one); the Codex slot is for a plain Codex chat with no ticket.
func slotApplies(slot CardSlot, m Meta) bool {
	switch slot {
	case SlotClaudeDialog:
		return (m.Ticket == "" || m.FixOf != "") && m.Harness == string(harness.Claude)
	case SlotCodexQuestion:
		return m.Ticket == "" && m.Harness == string(harness.Codex)
	}
	return true
}

// SessionClass decides which card slots apply to a session.
type SessionClass int

const (
	ClassPlain SessionClass = iota
	ClassFlow               // Design or Triage
	ClassQueueAgent
	ClassFixAgent
)

// classSlots is the class table, in display order: live blocker, ticket ask,
// printed round. A dialog slot is a live blocker too and sits before the ask.
var classSlots = map[SessionClass][]CardSlot{
	ClassPlain:      {SlotLiveBlocker, SlotClaudeDialog, SlotCodexQuestion, SlotTicketAsk, SlotRound},
	ClassFlow:       {SlotLiveBlocker, SlotTicketAsk, SlotRound},
	ClassQueueAgent: {SlotLiveBlocker, SlotTicketAsk},
	ClassFixAgent:   {SlotLiveBlocker, SlotClaudeDialog, SlotTicketAsk, SlotRound},
}

// askAddress is the ticket whose ask a session's chat lists: the run of a Queue
// agent, what a Fix agent fixes (which may be a project name, then no ask), or
// the ticket a plain session belongs to. Flow sessions (Design, Triage) keep no
// fallback: their Ticket is a map address, not a ticket with an ask.
func askAddress(m Meta) string {
	switch {
	case m.RunTicket != "":
		return m.RunTicket
	case m.FixOf != "":
		return m.FixOf
	case ClassOf(m) == ClassPlain:
		return m.Ticket
	}
	return ""
}

// TicketAskCard is an open ticket ask as a Question card. Its id is the ticket
// address and the ask's state token, so a new or re-paused ask is a new card.
func TicketAskCard(address string, q ticketlog.Question, state string) []wire.QuestionCard {
	cq := wire.QuestionCardQuestion{
		Kind: q.Kind, Title: q.Summary, Body: q.Detail, Yes: q.Yes, No: q.No,
		Recommended: q.Recommended,
	}
	for _, l := range q.Links {
		cq.Links = append(cq.Links, wire.QuestionLink{Label: l.Label, URL: l.URL})
	}
	for _, o := range q.Options {
		cq.Options = append(cq.Options, wire.QuestionCardOption{ID: o.ID, Label: o.Label, Consequence: o.Consequence})
	}
	cq.Pictures = ComparePictures(address, q.Pictures)
	return []wire.QuestionCard{{Source: wire.CardSourceTicketAsk, ID: address + "#" + state, Questions: []wire.QuestionCardQuestion{cq}}}
}

// ComparePictures is the question's two pictures, with the URLs that serve them.
// address is the ticket's; the picture route takes its epic.
func ComparePictures(address string, p *ticketlog.QuestionPictures) []mockreview.ComparePicture {
	if p == nil {
		return nil
	}
	epic, _, _ := strings.Cut(address, "/")
	side := func(label string, pic ticketlog.QuestionPicture) mockreview.ComparePicture {
		query := url.Values{"address": {epic}, "question": {pic.File}}
		marks := pic.Marks
		if marks == nil {
			marks = [][4]float64{}
		}
		return mockreview.ComparePicture{
			Label: label, Src: mockreview.PicturePath + "?" + query.Encode(),
			W: pic.Width, H: pic.Height, Marks: marks,
		}
	}
	return []mockreview.ComparePicture{side("Mock", p.Mock), side("Build", p.Build)}
}

// SplitTicketAskID is the ticket address and state token of a ticket-ask card id.
func SplitTicketAskID(id string) (address, state string, ok bool) {
	return strings.Cut(id, "#")
}

// CodexFreeTextID is the id of the card's last row, the free-text row that
// stands for Codex's "None of the above".
const CodexFreeTextID = "other"

// CodexQuestionCard is an open request_user_input call as a Question card. Its
// id is the call id; an option's id is its 1-based position, the digit that
// picks it in Codex's overlay. A free-text row follows the numbered ones.
func CodexQuestionCard(q codexsession.OpenQuestion) []wire.QuestionCard {
	qs := make([]wire.QuestionCardQuestion, len(q.Questions))
	for i, it := range q.Questions {
		cq := wire.QuestionCardQuestion{Kind: "options", Label: strconv.Itoa(i + 1), Title: headed(it.Header, it.Question), Question: it.Question}
		for j, o := range it.Options {
			cq.Options = append(cq.Options, wire.QuestionCardOption{ID: strconv.Itoa(j + 1), Label: o.Label, Description: o.Description})
		}
		cq.Options = append(cq.Options, wire.QuestionCardOption{ID: CodexFreeTextID, Label: "None of the above", Text: true})
		qs[i] = cq
	}
	return []wire.QuestionCard{{Source: wire.CardSourceCodex, ID: q.CallID, Questions: qs}}
}

// headed prefixes a question with its short header ("Approach: Which rows?"),
// since the card's Label is the question number and no longer carries it.
func headed(header, question string) string {
	if header == "" {
		return question
	}
	return header + ": " + question
}

// ClaudeDialogCard is a held AskUserQuestion call as a Question card. Its id is
// the tool_use_id; an option's id is its 1-based position, and every question
// without a preview ends in an "Other" row the person types into.
func ClaudeDialogCard(req ops.AskHookRequest) []wire.QuestionCard {
	qs := make([]wire.QuestionCardQuestion, len(req.Questions))
	for i, it := range req.Questions {
		cq := wire.QuestionCardQuestion{Kind: "options", Label: strconv.Itoa(i + 1), Title: headed(it.Header, it.Question)}
		if it.MultiSelect {
			cq.Kind = "multi-select"
		}
		for j, o := range it.Options {
			opt := wire.QuestionCardOption{ID: strconv.Itoa(j + 1), Label: o.Label, Description: o.Description}
			// Claude's dialog shows no preview on a multi-select question.
			if !it.MultiSelect {
				opt.Preview = o.Preview
			}
			cq.Options = append(cq.Options, opt)
		}
		if !it.HasPreview() {
			cq.Options = append(cq.Options, wire.QuestionCardOption{ID: "other", Label: "Other", Text: true})
		}
		qs[i] = cq
	}
	return []wire.QuestionCard{{Source: wire.CardSourceClaudeDialog, ID: req.ToolUseID, Questions: qs}}
}

// ClassOf is the class of a session.
func ClassOf(m Meta) SessionClass {
	switch {
	case strings.HasPrefix(m.ID, queue.AgentIDPrefix):
		return ClassQueueAgent
	case m.FixOf != "":
		return ClassFixAgent
	case m.Flow.Flow != "":
		return ClassFlow
	}
	return ClassPlain
}

// CardSources holds the cards each slot produced for one session.
type CardSources map[CardSlot][]wire.QuestionCard

// BuildCards picks the cards a session of the class shows: the slots that
// apply, in slot order, and only the first live blocker while one is open. It
// is never nil.
func BuildCards(class SessionClass, src CardSources) []wire.QuestionCard {
	out := []wire.QuestionCard{}
	for _, slot := range classSlots[class] {
		cards := src[slot]
		if slot.isLiveBlocker() && len(cards) > 0 {
			return append(out, cards...)
		}
		out = append(out, cards...)
	}
	return out
}

// RoundCard is the printed round as one Question card, or no cards. Its id is
// the round's labels and titles, so it holds across reads and changes with a
// new round.
func RoundCard(round []wire.SessionRoundCard) []wire.QuestionCard {
	if len(round) == 0 {
		return nil
	}
	keys := make([]string, len(round))
	qs := make([]wire.QuestionCardQuestion, len(round))
	for i, c := range round {
		keys[i] = c.Label + ":" + c.Title
		q := wire.QuestionCardQuestion{
			Kind: c.Kind, Label: c.Label, Title: c.Title, Body: c.Body, Yes: c.Yes, No: c.No,
			Recommended: c.Recommended, RecommendedIDs: c.RecommendedIDs, Links: c.Links, Note: c.Note,
		}
		for _, o := range c.Options {
			q.Options = append(q.Options, wire.QuestionCardOption{ID: o.ID, Label: o.Label, Consequence: o.Consequence})
		}
		qs[i] = q
	}
	return []wire.QuestionCard{{Source: wire.CardSourceRound, ID: strings.Join(keys, "|"), Questions: qs}}
}

// SessionCards is the questions list of a session's chat response.
func SessionCards(m Meta, round []wire.SessionRoundCard) []wire.QuestionCard {
	return BuildCards(ClassOf(m), CardSources{SlotRound: RoundCard(round)})
}
