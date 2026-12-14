package judges_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

var (
	secondFollowUp = tickets.Address{Project: "proj", Epic: "follow-ups", ID: "06"}
	secondJudge    = tickets.Address{Project: "proj", Epic: "one-offs", ID: "02"}
)

// onePart is a ready result of one part, as a second judge would send it.
func onePart(title string, estimate int) wirejudges.Result {
	return readyResult(func(res *wirejudges.Result) {
		res.Parts = res.Parts[:1]
		res.Parts[0].Title, res.Parts[0].Estimate = title, estimate
	})
}

// judgeSecond makes a second follow-up with its own judge, and stamps both
// follow-ups with the commit their judge read.
func (r rig) judgeSecond(t *testing.T) {
	t.Helper()
	write(t, r.h.TicketStore, "follow-ups", "06", "judged", servertest.TicketOpts{CreatedAt: "2026-03-06T00:00:00Z"})
	if err := r.judges.Create(secondJudge, secondFollowUp, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.judges.SaveCheckout(secondJudge, "", r.checkout); err != nil {
		t.Fatal(err)
	}
	write(t, r.h.TicketStore, secondJudge.Epic, secondJudge.ID, "judge-too", servertest.TicketOpts{Type: "judge"})
	for path, commit := range map[string]string{
		judgedPath(r.h.TicketStore): "1111111",
		filepath.Join(r.h.TicketStore, "proj", "follow-ups", "issues", "06-judged.md"): "2222222",
	} {
		err := schema.UpdateTicket(path, func(tk *schema.Ticket) {
			tk.JudgeCommit = commit
			if strings.HasSuffix(path, "06-judged.md") {
				tk.CurrentJudge, tk.JudgeState = secondJudge.String(), schema.JudgeStateJudging
			}
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	r.all(t, secondJudge)
}

func readyTickets(t *testing.T, r rig) []string {
	t.Helper()
	var out []string
	for _, p := range readyIssues(t, r.h.TicketStore) {
		if !strings.HasSuffix(p, "code-review.md") {
			out = append(out, p)
		}
	}
	return out
}

func TestSubmit_TwoRelatedReadyResultsEndAsOneTicket(t *testing.T) {
	r, _ := judging(t, nil)
	r.judgeSecond(t)

	if got := r.submit(t, judge, judged, onePart("first", 3000)); got.Refused {
		t.Fatalf("first refused: %s", got.Message)
	}
	if got := r.submit(t, secondJudge, secondFollowUp, onePart("second", 4000)); got.Refused {
		t.Fatalf("second refused: %s", got.Message)
	}

	made := readyTickets(t, r)
	if len(made) != 1 {
		t.Fatalf("tickets = %q, want one", made)
	}
	tk, err := schema.ParseTicket(made[0])
	if err != nil {
		t.Fatal(err)
	}
	if got := tk.OriginalAddress.String(); got != judged.String()+", "+secondFollowUp.String() {
		t.Errorf("original_address = %q, want both follow-ups", got)
	}
	if tk.ExpectedContextWindow != 4470+5960 || tk.PlainEstimate != 7000 {
		t.Errorf("window = %d, plain = %d; want 10430 and 7000", tk.ExpectedContextWindow, tk.PlainEstimate)
	}
	text := read(t, made[0])
	for _, want := range []string{
		"# first and 1 more\n",
		"## What to build\n\n### From proj:follow-ups/05", "### From proj:follow-ups/06",
		"## Follow-ups\n\n### From proj:follow-ups/05", "- Judged commit: 1111111", "- Judged commit: 2222222",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("ticket lacks %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "- Files: a.go"); n != 2 {
		t.Errorf("ticket has %d cited-file lines, want 2:\n%s", n, text)
	}
	if paths := archivedPaths(t, r.h.TicketStore); len(paths) != 2 {
		t.Fatalf("archived = %q, want both follow-ups", paths)
	} else {
		for _, p := range paths {
			if got := read(t, p); !strings.Contains(got, "- reason: promoted") {
				t.Errorf("archived %s = %s, want promoted", p, got)
			}
		}
	}
}

func TestSubmit_TheFixBatchSettingsLimitHowManyFollowUpsShareATicket(t *testing.T) {
	r, _ := judging(t, nil)
	r.judgeSecond(t)
	project := filepath.Join(r.h.TicketStore, "proj", "project.json")
	if err := os.WriteFile(project, []byte(`{"name":"proj","fix-batch":{"max-follow-ups":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r.submit(t, judge, judged, onePart("first", 3000))
	r.submit(t, secondJudge, secondFollowUp, onePart("second", 4000))
	if made := readyTickets(t, r); len(made) != 2 {
		t.Errorf("tickets = %q, want two with fix-batch.max-follow-ups 1", made)
	}
}

func TestSubmit_ReadyResultsOfDifferentHarnessesEndAsTwoTickets(t *testing.T) {
	r, _ := judging(t, nil)
	r.judgeSecond(t)
	if got := r.submit(t, judge, judged, onePart("first", 3000)); got.Refused {
		t.Fatalf("first refused: %s", got.Message)
	}
	project := filepath.Join(r.h.TicketStore, "proj", "project.json")
	if err := os.WriteFile(project, []byte(`{"name":"proj","agents":{"default-harness":"codex"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := r.submit(t, secondJudge, secondFollowUp, onePart("second", 4000)); got.Refused {
		t.Fatalf("second refused: %s", got.Message)
	}

	if made := readyTickets(t, r); len(made) != 2 {
		t.Errorf("tickets = %q, want two", made)
	}
}
