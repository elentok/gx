package judges_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets/schema"
)

// archivedPaths is the judged follow-up in the archive epic, none before a close.
func archivedPaths(t *testing.T, store string) []string {
	t.Helper()
	got, err := filepath.Glob(filepath.Join(store, "proj", "follow-ups-archived", "issues", "*-judged.md"))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// judging is a server whose judge has read all of its follow-up's assignment.
func judging(t *testing.T) (rig, func() schema.Ticket) {
	t.Helper()
	r := start(t, nil)
	r.create(t, judge, "")
	r.current(t, judge)
	judgeTicket := r.judgeTicket(t)
	r.all(t, judge)
	return r, judgeTicket
}

func TestSubmit_AClosingResultArchivesTheFollowUp(t *testing.T) {
	for _, reason := range []wirejudges.CloseReason{wirejudges.CloseFixed, wirejudges.CloseObsolete} {
		t.Run(string(reason), func(t *testing.T) {
			r, _ := judging(t)
			res := closeAs(reason)
			res.Evidence = "gone in abc1234\n## Evidence\nsee a.go"

			if got := r.submit(t, judge, judged, res); got.Refused {
				t.Fatalf("refused: %s", got.Message)
			}

			if _, err := os.Stat(judgedPath(r.h.TicketStore)); !os.IsNotExist(err) {
				t.Errorf("stat of the open follow-up: %v, want it gone", err)
			}
			paths := archivedPaths(t, r.h.TicketStore)
			if len(paths) != 1 {
				t.Fatalf("archived = %q, want the follow-up", paths)
			}
			text, err := os.ReadFile(paths[0])
			if err != nil {
				t.Fatal(err)
			}
			want := "- reason: " + string(reason) + "\n- note: gone in abc1234 ## Evidence see a.go\n- original: " + judged.String()
			if !strings.Contains(string(text), want) {
				t.Errorf("archived ticket = %s, want the resolution %q", text, want)
			}
			if tk, events := r.saved(t); tk.Status != schema.StatusCancelled || tk.JudgeResult == "" || len(events) != 1 {
				t.Errorf("status %q, result %q, %d logged; want cancelled with its one result", tk.Status, tk.JudgeResult, len(events))
			}
		})
	}
}

func TestSubmit_ARefusedCloseSavesNothing(t *testing.T) {
	r, judgeTicket := judging(t)
	path := judgedPath(r.h.TicketStore)
	// A done follow-up is one the close refuses, after the result was written.
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed))

	if !got.Refused || got.Reason != wirejudges.ReasonBadResult || !strings.Contains(got.Message, "only draft or open") {
		t.Errorf("got %+v, want the close's refusal", got)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, events := r.saved(t); string(after) != string(before) || len(events) > 0 {
		t.Errorf("follow-up = %s, log %+v; want it unchanged", after, events)
	}
	if status := judgeTicket().IterationStatus; status != "" {
		t.Errorf("judge iteration status = %q, want the judge unchanged", status)
	}
}

func TestFinishSaved_ReportsAJudgeThatClosedItsFollowUp(t *testing.T) {
	r, judgeTicket := judging(t)
	if got := r.submit(t, judge, judged, closeAs(wirejudges.CloseFixed)); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}
	// As if the server stopped before the report, and the address went to a new follow-up.
	write(t, r.h.TicketStore, judged.Epic, judged.ID, "judged", servertest.TicketOpts{})
	path := filepath.Join(r.h.TicketStore, judge.Project, judge.Epic, "issues", "01-judge.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.IterationStatus = "" }); err != nil {
		t.Fatal(err)
	}

	records := judges.New(judges.Deps{StateDir: r.h.StateDir, Projects: storeProjects(r.h.TicketStore)})
	if err := records.FinishSaved(judge); err != nil {
		t.Fatal(err)
	}

	if status := judgeTicket().IterationStatus; status != schema.IterationStatusFinished {
		t.Errorf("judge iteration status = %q, want finished", status)
	}
}
