package ticketlog

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func pausedTicket(t *testing.T, body string) (tickets.Epic, tickets.Ticket) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "01-a.md")
	if err := os.WriteFile(path, []byte("---\nid: \"01\"\nstatus: paused\npause_reason: self-reported\ntype: implement\n---\n"+body), 0o644); err != nil {
		t.Fatal(err)
	}
	tk := tickets.Ticket{Path: path, Status: "paused", PauseReason: schema.PauseSelfReported, Body: body}
	return tickets.Epic{Tickets: []tickets.Ticket{tk}}, tk
}

// Seam 7: a ticket paused for an answer shows the open question's summary.
func TestPauseDetail_AnswerClassReadsLogSummary(t *testing.T) {
	t.Parallel()
	e, tk := pausedTicket(t, "# A\n")
	q := LogEvent{Type: EventPauseQuestion, By: "gx", Summary: "Adopt it as **done**?", Text: "Adopt it as done?"}
	if _, err := AppendLog(tk.Path, q); err != nil {
		t.Fatal(err)
	}
	if got, want := PauseDetail(e, tk), "Adopt it as done?"; got != want {
		t.Errorf("PauseDetail = %q, want %q", got, want)
	}
}

func TestPauseDetail_RepairClassReadsLatestLogReason(t *testing.T) {
	t.Parallel()
	e, tk := pausedTicket(t, "# A\n")
	tk.PauseReason = schema.PauseIterationError
	e.Tickets[0] = tk
	for _, reason := range []string{"Old failure.", "\n**merge_conflict** in `a_b.go`\nmore"} {
		if _, err := AppendLog(tk.Path, LogEvent{Type: EventPauseRepair, By: "gx", Reason: reason}); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := PauseDetail(e, tk), "merge_conflict in a_b.go"; got != want {
		t.Errorf("PauseDetail = %q, want %q", got, want)
	}
}

func TestPauseDetail_StripsOnlyPairedMarkers(t *testing.T) {
	t.Parallel()
	for summary, want := range map[string]string{
		"Keep blocked_by?":                  "Keep blocked_by?",
		"**bold** _emphasis_ `code`":        "bold emphasis code",
		"*a* *b* and ***c***":               "a b and c",
		"**Keep `blocked_by`**, _really_?":  "Keep blocked_by, really?",
		"Run `go test ./..._test` for `*`?": "Run go test ./..._test for *?",
		"Is __init__.py or _private used?":  "Is __init__.py or _private used?",
		"Match *.go and *.ts in a_b_c?":     "Match *.go and *.ts in a_b_c?",
		"Does 2 * 3 * 4 hold for snake_?":   "Does 2 * 3 * 4 hold for snake_?",
	} {
		e, tk := pausedTicket(t, "# A\n")
		if _, err := AppendLog(tk.Path, LogEvent{Type: EventPauseQuestion, By: "gx", Summary: summary}); err != nil {
			t.Fatal(err)
		}
		if got := PauseDetail(e, tk); got != want {
			t.Errorf("PauseDetail(%q) = %q, want %q", summary, got, want)
		}
	}
}

// An old ticket that still carries the section, with no log, keeps displaying.
func TestPauseDetail_AnswerClassFallsBackToOldSection(t *testing.T) {
	t.Parallel()
	e, tk := pausedTicket(t, "# A\n\n"+tickets.LegacyAnswerHeading+"\n\nOld question?\n")
	if got, want := PauseDetail(e, tk), "Old question?"; got != want {
		t.Errorf("PauseDetail = %q, want %q", got, want)
	}
}
