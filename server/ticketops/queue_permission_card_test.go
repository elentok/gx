package ticketops_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// permissionCard waits for the Queue agent's chat to list a permission card and
// returns the whole list.
func (a *askedQueueAgent) permissionCard(t *testing.T) []wire.QuestionCard {
	t.Helper()
	var cards []wire.QuestionCard
	servertest.WaitFor(t, 30*time.Second, "the permission card", func() bool {
		cards = a.cards(t)
		return len(cards) > 0 && cards[0].Source == wire.CardSourcePermission
	})
	return cards
}

func (a *askedQueueAgent) decide(t *testing.T, cardID, choice string) wire.SessionResult {
	t.Helper()
	res, err := a.h.Client.Sessions.Answer(context.Background(), wire.SessionAnswerRequest{
		ID: a.session, Source: wire.CardSourcePermission, CardID: cardID,
		Answers: []wire.SessionAnswer{{Choice: choice}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (a *askedQueueAgent) decisions(t *testing.T) []string {
	t.Helper()
	evs, err := ticketlog.ReadLog(a.ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range evs {
		if ev.Type == ticketlog.EventPausePermission {
			out = append(out, ev.Decision)
		}
	}
	return out
}

func TestTicketAskCard_QueuePermissionCardBeforeThePauseNeedsNoTyping(t *testing.T) {
	t.Parallel()
	gate, release := servertest.GateDwell()
	a := startAskedQueueAgent(t, true, gate)
	cards := a.permissionCard(t)
	if len(cards) != 1 || len(cards[0].Questions) != 1 {
		t.Fatalf("cards = %+v, want one single-question card", cards)
	}
	q := cards[0].Questions[0]
	if q.Title == "" || !strings.Contains(q.Body, "rg foo") {
		t.Errorf("question = %+v, want the dialog's question, title and body", q)
	}
	var labels []string
	for _, o := range q.Options {
		labels = append(labels, o.Label)
	}
	if !slices.Equal(labels, []string{"Approve", "Deny"}) {
		t.Errorf("options = %v, want exactly Approve and Deny", labels)
	}
	if tk, err := schema.ParseTicket(a.ticketPath); err != nil || tk.Status != schema.StatusClaimed {
		t.Fatalf("ticket = %v, %v; want claimed before the dwell ends", tk.Status, err)
	}
	keys, err := a.h.Client.Sessions.Keys(context.Background(), wire.SessionKeysRequest{ID: a.session, Key: "enter"})
	if err != nil || keys.Reason != wire.ReasonSessionReadOnly {
		t.Errorf("raw keys = %+v, %v; want %s", keys, err, wire.ReasonSessionReadOnly)
	}
	if res := a.decide(t, cards[0].ID+"0", "allow"); res.Reason != wire.ReasonStale {
		t.Errorf("stale card answer = %+v, want %s", res, wire.ReasonStale)
	}
	if res := a.decide(t, cards[0].ID, ""); res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("dismiss = %+v, want %s", res, wire.ReasonSessionBadRequest)
	}
	if got := a.decisions(t); len(got) != 0 {
		t.Fatalf("decisions = %v; a refused answer must reach nothing", got)
	}
	if res := a.decide(t, cards[0].ID, "allow"); res.Refused {
		t.Fatalf("approve refused: %+v", res)
	}
	release()
	// Negative wait: a pause would show once the dwell's re-check has run.
	time.Sleep(300 * time.Millisecond)
	if tk, err := schema.ParseTicket(a.ticketPath); err != nil || tk.Status != schema.StatusClaimed {
		t.Errorf("ticket = %v, %v; an early answer must keep it claimed", tk.Status, err)
	}
	if got := a.decisions(t); !slices.Equal(got, []string{"allow"}) {
		t.Errorf("decisions = %v, want allow", got)
	}
}

func TestTicketAskCard_QueuePermissionDenyIsAccepted(t *testing.T) {
	t.Parallel()
	a := startAskedQueueAgent(t, true)
	cards := a.permissionCard(t)
	if res := a.decide(t, cards[0].ID, "deny"); res.Refused {
		t.Fatalf("deny refused: %+v", res)
	}
	if got := a.decisions(t); !slices.Equal(got, []string{"deny"}) {
		t.Errorf("decisions = %v, want deny", got)
	}
}

// An answer after the dwell ends the blocked pause, from either web place.
func TestTicketAskCard_QueuePermissionAnswerAfterThePauseReclaims(t *testing.T) {
	t.Parallel()
	answers := map[string]func(t *testing.T, a *askedQueueAgent, card wire.QuestionCard){
		"chat card": func(t *testing.T, a *askedQueueAgent, card wire.QuestionCard) {
			if res := a.decide(t, card.ID, "allow"); res.Refused {
				t.Fatalf("approve refused: %+v", res)
			}
		},
		"ticket page": func(t *testing.T, a *askedQueueAgent, _ wire.QuestionCard) {
			res, err := a.h.Client.Tickets.AgentAnswerRequest(context.Background(), wire.QueueRequest{
				Address: answerAddr, Decision: "allow", RequestID: a.detail(t).Permission.RequestID,
			})
			if err != nil || res.Refused {
				t.Fatalf("ticket approve = %+v, %v", res, err)
			}
		},
	}
	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gate, release := servertest.GateDwell()
			a := startAskedQueueAgent(t, true, gate)
			a.permissionCard(t)
			release()
			servertest.WaitStatus(t, a.ticketPath, schema.StatusLegacyAnswer)
			answer(t, a, a.permissionCard(t)[0])
			servertest.WaitStatus(t, a.ticketPath, schema.StatusClaimed)
		})
	}
}
