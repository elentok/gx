package questionseed

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/ticketlog"
)

func writeTicket(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "01-x.md")
	if err := os.WriteFile(path, []byte("---\nid: \"01\"\nstatus: paused\n---\n\n# X\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReplace_AnswersTheOpenQuestionAndAsksTheNext(t *testing.T) {
	path := writeTicket(t)
	if err := Seed(path, Question{Summary: "old?", Handoff: "h"}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Replace(path, Question{Summary: "new?", Handoff: "h2"}); err != nil {
		t.Fatal(err)
	}
	// The server publishes a change only when the ticket file's bytes differ.
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(after), string(before)) || len(after) == len(before) {
		t.Errorf("ticket file = %q, want %q with a note after it", after, before)
	}
	evs, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	rounds := ticketlog.AllRounds(evs)
	if len(rounds) != 2 || rounds[0].End == nil || rounds[0].End.Type != ticketlog.EventPauseAnswer {
		t.Fatalf("rounds = %+v, want the old one answered and a second", rounds)
	}
	if open := ticketlog.OpenQuestion(evs); open == nil || open.Summary != "new?" || open.By != "agent" || open.Handoff != "h2" {
		t.Errorf("open question = %+v, want the agent's new?", open)
	}
}

func TestReplace_RefusesATicketWithNoOpenQuestion(t *testing.T) {
	path := writeTicket(t)
	err := Replace(path, Question{Summary: "new?", Handoff: "h"})
	if err == nil || !strings.Contains(err.Error(), "no open question") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if evs, err := ticketlog.ReadLog(path); err != nil || len(evs) != 0 {
		t.Errorf("log = %v, %v, want it untouched", evs, err)
	}
}

func TestSeed_EarlierRoundsAreAnsweredAndTheLastQuestionIsOpen(t *testing.T) {
	path := writeTicket(t)
	err := Seed(path, Question{
		Summary: "open?", Handoff: "notes",
		Earlier: []Round{
			{Summary: "first?", Handoff: "h", Reply: "yes"},
			{Summary: "second?", Handoff: "h", Choice: "a", Note: "because"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	evs, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	rounds := ticketlog.AllRounds(evs)
	if len(rounds) != 3 {
		t.Fatalf("got %d rounds, want 3", len(rounds))
	}
	if open := ticketlog.OpenQuestion(evs); open == nil || open.Summary != "open?" || open.By != "agent" {
		t.Errorf("open question = %+v, want the agent's open?", open)
	}
	var notes []string
	for _, ev := range evs {
		if ev.Type == ticketlog.EventPauseAnswer {
			notes = append(notes, ev.Note)
		}
	}
	if len(notes) != 2 || notes[1] != "because" {
		t.Errorf("answer notes = %q, want the second to be because", notes)
	}
}
