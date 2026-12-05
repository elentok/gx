package judges_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// asking is a follow-up whose judge submitted result, a question.
func asking(t *testing.T, result wirejudges.Result) (rig, func() schema.Ticket) {
	t.Helper()
	r, judgeTicket := judging(t, nil)
	if got := r.submit(t, judge, judged, result); got.Refused {
		t.Fatalf("question refused: %s", got.Message)
	}
	return r, judgeTicket
}

// answer answers the follow-up at judged through the client.
func (r rig) answer(t *testing.T, address, choice, note string) (refused bool, message string) {
	t.Helper()
	res, err := r.h.Client.Judges.AnswerFollowUp(context.Background(), address, choice, note)
	if err != nil {
		t.Fatal(err)
	}
	return res.Refused, res.Message
}

// answers lists the judge.answer events of the follow-up at path.
func answers(t *testing.T, path string) []ticketlog.LogEvent {
	t.Helper()
	events, err := ticketlog.ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	return slices.DeleteFunc(events, func(e ticketlog.LogEvent) bool { return e.Type != ticketlog.EventJudgeAnswer })
}

func oneOffCount(t *testing.T, store string) int {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(store, "proj", "one-offs", "issues", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	return len(got)
}

func TestAnswer_TheRecommendedOptionPublishesTheTicketsAndStartsNoJudge(t *testing.T) {
	r, _ := asking(t, questionResult())
	tk, _ := r.saved(t)
	if tk.JudgeState != schema.JudgeStateAsking || tk.JudgeResult != schema.JudgeResultQuestion {
		t.Fatalf("after the question: state %q, result %q; want asking, question", tk.JudgeState, tk.JudgeResult)
	}
	if status := schemaOneOff(t, r.h.TicketStore).IterationStatus; status != schema.IterationStatusFinished {
		t.Errorf("judge iteration status = %q, want finished", status)
	}

	if refused, msg := r.answer(t, judged.String(), "a", ""); refused {
		t.Fatalf("refused: %s", msg)
	}

	if got := len(readyIssues(t, r.h.TicketStore)); got != 3 {
		t.Errorf("ready tickets = %d, want the code review ticket and the 2 parts", got)
	}
	tk, _ = r.saved(t)
	if tk.JudgeState != schema.JudgeStateResult || tk.JudgeResult != schema.JudgeResultReady {
		t.Errorf("follow-up: state %q, result %q; want result, ready", tk.JudgeState, tk.JudgeResult)
	}
	if got := oneOffCount(t, r.h.TicketStore); got != 1 {
		t.Errorf("one-offs = %d, want only the first judge", got)
	}
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the follow-up", paths)
	}
	if got := answers(t, paths[0]); len(got) != 1 || got[0].Choice != "a" {
		t.Errorf("answers logged = %+v, want one for a", got)
	}
}

func TestAnswer_ALateAnswerKeepsTheJudgesHarness(t *testing.T) {
	r, _ := judging(t, nil)
	r.recreateOn(t, "claude")
	if got := r.submit(t, judge, judged, questionResult()); got.Refused {
		t.Fatalf("question refused: %s", got.Message)
	}
	project := filepath.Join(r.h.TicketStore, "proj", "project.json")
	if err := os.WriteFile(project, []byte(`{"name":"proj","agents":{"default-harness":"codex"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if refused, msg := r.answer(t, judged.String(), "a", ""); refused {
		t.Fatalf("refused: %s", msg)
	}

	wantPublished(t, r.h.TicketStore, "claude", 4470, 5960)
}

func TestAnswer_AWhitespaceNoteOnTheRecommendedOptionIsNoNote(t *testing.T) {
	r, _ := asking(t, questionResult())

	if refused, msg := r.answer(t, judged.String(), "a", "  \n\t "); refused {
		t.Fatalf("refused: %s", msg)
	}

	if got := len(readyIssues(t, r.h.TicketStore)); got != 3 {
		t.Errorf("ready tickets = %d, want the code review ticket and the 2 parts", got)
	}
	tk, _ := r.saved(t)
	if tk.JudgeState != schema.JudgeStateResult || tk.JudgeResult != schema.JudgeResultReady {
		t.Errorf("follow-up: state %q, result %q; want result, ready", tk.JudgeState, tk.JudgeResult)
	}
	if got := oneOffCount(t, r.h.TicketStore); got != 1 {
		t.Errorf("one-offs = %d, want only the first judge", got)
	}
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the follow-up", paths)
	}
	if got := answers(t, paths[0]); len(got) != 1 || got[0].Note != "" {
		t.Errorf("answers logged = %+v, want one with an empty note", got)
	}
}

func TestAnswer_AnotherOptionOrANoteStartsOneJudgeThatHoldsTheAnswer(t *testing.T) {
	for name, c := range map[string]struct{ choice, note, want string }{
		"another option":         {"b", "", "The person answered: b"},
		"a note on the favorite": {"a", "mind the cache", "The person's note: mind the cache"},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := asking(t, questionResult())

			if refused, msg := r.answer(t, judged.String(), c.choice, c.note); refused {
				t.Fatalf("refused: %s", msg)
			}

			tk, _ := r.saved(t)
			if tk.CurrentJudge == "" || tk.CurrentJudge == judge.String() || tk.JudgeState != "" || tk.JudgeResult != "" {
				t.Fatalf("follow-up: judge %q, state %q, result %q; want a new judge and no result", tk.CurrentJudge, tk.JudgeState, tk.JudgeResult)
			}
			if got := oneOffCount(t, r.h.TicketStore); got != 2 {
				t.Errorf("one-offs = %d, want the first judge and one new one", got)
			}
			if !skipsPace(t, r.h.TicketStore, tk.CurrentJudge) {
				t.Error("the judge of an answer does not skip the pace")
			}
			next, err := tickets.ParseAddress(tk.CurrentJudge, tickets.AddressContext{})
			if err != nil {
				t.Fatal(err)
			}
			if text := r.part(t, next, 1).Text; !strings.Contains(text, c.want) || !strings.Contains(text, "which?") {
				t.Errorf("new assignment = %q, want the question and %q", text, c.want)
			}
			if got := answers(t, judgedPath(r.h.TicketStore)); len(got) != 1 || got[0].Choice != c.choice || got[0].Note != c.note {
				t.Errorf("answers logged = %+v, want one for %q %q", got, c.choice, c.note)
			}
		})
	}
}

func TestAnswer_ARecommendedAnswerThatFailsTheRecheckStartsAJudgeAndPublishesNothing(t *testing.T) {
	// The Judge's checkout has pkg/a.go; the project folder does not.
	body := partBody("Change `pkg/a.go`.", "- `pkg/a.go`")
	r, _ := asking(t, questionResult(func(res *wirejudges.Result) { res.Parts = oneBody(body).Parts }))

	if refused, msg := r.answer(t, judged.String(), "a", ""); refused {
		t.Fatalf("refused: %s", msg)
	}

	if got := len(readyIssues(t, r.h.TicketStore)); got != 0 {
		t.Errorf("ready tickets = %d, want none", got)
	}
	tk, _ := r.saved(t)
	if tk.CurrentJudge == judge.String() || tk.JudgeResult != "" || tk.Status == schema.StatusCancelled {
		t.Errorf("follow-up: judge %q, result %q, status %q; want a new judge and the follow-up open", tk.CurrentJudge, tk.JudgeResult, tk.Status)
	}
	if !skipsPace(t, r.h.TicketStore, tk.CurrentJudge) {
		t.Error("the judge of a failed recheck does not skip the pace")
	}
}

func TestAnswer_ASecondQuestionIsRefusedAndTheJudgeKeepsRunning(t *testing.T) {
	r, _ := asking(t, questionResult())
	second := tickets.Address{Project: "proj", Epic: "one-offs", ID: "02"}
	write(t, r.h.TicketStore, second.Epic, second.ID, "second", servertest.TicketOpts{Type: "judge"})
	r.create(t, second, "")
	err := schema.UpdateTicket(judgedPath(r.h.TicketStore), func(tk *schema.Ticket) {
		tk.CurrentJudge, tk.JudgeState, tk.JudgeResult = second.String(), "", ""
	})
	if err != nil {
		t.Fatal(err)
	}
	r.all(t, second)

	got := r.submit(t, second, judged, questionResult())

	if !got.Refused || !strings.Contains(got.Message, "already asked its one question") {
		t.Errorf("got %+v, want a refusal for the second question", got)
	}
	tk, err := schema.ParseTicket(ticketPath(r.h.TicketStore, second.Epic, second.ID, "second"))
	if err != nil || tk.IterationStatus != "" {
		t.Errorf("second judge iteration status %q (err %v), want it still running", tk.IterationStatus, err)
	}
}

func TestAnswer_RefusesWhatIsNotAnAnswerToAQuestion(t *testing.T) {
	t.Run("a follow-up that is not asking", func(t *testing.T) {
		r, _ := judging(t, nil)
		if refused, _ := r.answer(t, judged.String(), "a", ""); !refused {
			t.Error("answer to a follow-up that asked nothing was accepted")
		}
		if got := answers(t, judgedPath(r.h.TicketStore)); len(got) != 0 {
			t.Errorf("answers logged = %+v, want none", got)
		}
	})
	t.Run("an option the question lacks", func(t *testing.T) {
		r, _ := asking(t, questionResult())
		refused, msg := r.answer(t, judged.String(), "z", "")
		if !refused || !strings.Contains(msg, "a, b") {
			t.Errorf("refused %v, %q; want a refusal that lists the options", refused, msg)
		}
		if tk, _ := r.saved(t); tk.JudgeState != schema.JudgeStateAsking {
			t.Errorf("state = %q, want it still asking", tk.JudgeState)
		}
	})
	t.Run("a second answer", func(t *testing.T) {
		r, _ := asking(t, questionResult())
		if refused, msg := r.answer(t, judged.String(), "b", ""); refused {
			t.Fatalf("first answer refused: %s", msg)
		}
		if refused, _ := r.answer(t, judged.String(), "a", ""); !refused {
			t.Error("a second answer was accepted")
		}
		if got := oneOffCount(t, r.h.TicketStore); got != 2 {
			t.Errorf("one-offs = %d, want one new judge only", got)
		}
		if got := answers(t, judgedPath(r.h.TicketStore)); len(got) != 1 {
			t.Errorf("answers logged = %d, want 1", len(got))
		}
	})
}

// schemaOneOff is the first judge's ticket.
func schemaOneOff(t *testing.T, store string) schema.Ticket {
	t.Helper()
	tk, err := schema.ParseTicket(ticketPath(store, judge.Epic, judge.ID, "judge"))
	if err != nil {
		t.Fatal(err)
	}
	return tk
}
