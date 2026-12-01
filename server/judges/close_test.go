package judges_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
func judging(t *testing.T, seed func(store string)) (rig, func() schema.Ticket) {
	t.Helper()
	r := start(t, seed)
	r.create(t, judge, "")
	r.current(t, judge)
	judgeTicket := r.judgeTicket(t)
	r.all(t, judge)
	return r, judgeTicket
}

func TestSubmit_AClosingResultArchivesTheFollowUp(t *testing.T) {
	for _, reason := range []wirejudges.CloseReason{wirejudges.CloseFixed, wirejudges.CloseObsolete} {
		t.Run(string(reason), func(t *testing.T) {
			r, _ := judging(t, nil)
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

// refusedUnchanged submits result and wants a refusal that says message, with
// the follow-up and the judge left as they were.
func refusedUnchanged(t *testing.T, r rig, judgeTicket func() schema.Ticket, result wirejudges.Result, message string) {
	t.Helper()
	path := judgedPath(r.h.TicketStore)
	before := read(t, path)

	got := r.submit(t, judge, judged, result)

	if !got.Refused || got.Reason != wirejudges.ReasonBadResult || !strings.Contains(got.Message, message) {
		t.Errorf("got %+v, want a refusal saying %q", got, message)
	}
	if paths := archivedPaths(t, r.h.TicketStore); len(paths) > 0 {
		t.Fatalf("archived = %q, want the follow-up left open", paths)
	}
	after := read(t, path)
	if _, events := r.saved(t); after != before || len(events) > 0 {
		t.Errorf("follow-up = %s, log %+v; want it unchanged", after, events)
	}
	if status := judgeTicket().IterationStatus; status != "" {
		t.Errorf("judge iteration status = %q, want the judge unchanged", status)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestSubmit_ARefusedCloseSavesNothing(t *testing.T) {
	r, judgeTicket := judging(t, nil)
	// A done follow-up is one the close refuses, after the result was written.
	if err := schema.UpdateTicket(judgedPath(r.h.TicketStore), func(tk *schema.Ticket) { tk.Status = schema.StatusDone }); err != nil {
		t.Fatal(err)
	}

	refusedUnchanged(t, r, judgeTicket, closeAs(wirejudges.CloseFixed), "only draft or open")
}

// ticketPath is the file of ticket id, whose title is slug.
func ticketPath(store, epic, id, slug string) string {
	return filepath.Join(store, "proj", epic, "issues", id+"-"+slug+".md")
}

func TestSubmit_ADuplicateClosesAndNotesTheKeptTicket(t *testing.T) {
	// A follow-up inside a Fix batch has its own row, noted on the batch ticket.
	seedBatched := func(t *testing.T) func(store string) {
		lists := seedLists(t)
		return func(store string) {
			lists(store)
			write(t, store, "follow-ups-archived", "01", "batched", servertest.TicketOpts{Status: "cancelled", OriginalAddress: "proj:follow-ups/02"})
			appendFile(t, ticketPath(store, "follow-ups-archived", "01", "batched"), "\n## Resolution\n\n- reason: promoted\n")
		}
	}
	for name, c := range map[string]struct {
		kept, epic, slug string
		evidence         string // what the kept ticket's Evidence holds already
	}{
		"an older follow-up": {kept: olderFollowUp, epic: "follow-ups", slug: "older-follow-up", evidence: "seen in a.go"},
		"an unbuilt ticket":  {kept: "proj:work/01", epic: "work", slug: "batch-ticket"},
		"a Backlog ticket":   {kept: "proj:later/01", epic: "later", slug: "backlog-ticket"},
		"a batched one":      {kept: "proj:follow-ups-archived/01", epic: "work", slug: "batch-ticket"},
	} {
		t.Run(name, func(t *testing.T) {
			seed := seedBatched(t)
			r, _ := judging(t, func(store string) {
				seed(store)
				if c.evidence != "" {
					appendFile(t, ticketPath(store, c.epic, "01", c.slug), "\n## Evidence\n\n"+c.evidence+"\n")
				}
			})
			res := duplicateOf(c.kept)
			res.Evidence = "adds b.go\n## Comments\nand c.go"
			first := time.Now().Format(time.DateOnly)

			if got := r.submit(t, judge, judged, res); got.Refused {
				t.Fatalf("refused: %s", got.Message)
			}

			paths := archivedPaths(t, r.h.TicketStore)
			if len(paths) != 1 {
				t.Fatalf("archived = %q, want the follow-up", paths)
			}
			want := "- reason: duplicate\n- note: " + c.kept + " adds b.go ## Comments and c.go\n"
			if text := read(t, paths[0]); !strings.Contains(text, want) {
				t.Errorf("archived ticket = %s, want the resolution %q", text, want)
			}
			text := read(t, ticketPath(r.h.TicketStore, c.epic, "01", c.slug))
			evidence := schema.Section(schema.ParseBody(text), "Evidence")
			line := func(date string) string {
				note := "- Seen again in " + judged.String() + " on " + date + ": adds b.go ## Comments and c.go"
				if c.evidence != "" {
					return c.evidence + "\n\n" + note
				}
				return note
			}
			// The day can change while the submit runs.
			if got := strings.TrimSpace(evidence); got != line(first) && got != line(time.Now().Format(time.DateOnly)) {
				t.Errorf("Evidence of %s = %q, want %q", c.kept, got, line(first))
			}
		})
	}
}

func TestSubmit_AFailedSeenAgainNoteRefusesTheDuplicate(t *testing.T) {
	r, judgeTicket := judging(t, seedLists(t))
	issues := filepath.Dir(ticketPath(r.h.TicketStore, "later", "01", "backlog-ticket"))
	if err := os.Chmod(issues, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(issues, 0o755) })

	refusedUnchanged(t, r, judgeTicket, duplicateOf("proj:later/01"), "seen again")
}

func TestSubmit_RefusesAKeptTicketThatNoLongerQualifies(t *testing.T) {
	set := func(t *testing.T, path string, change func(*schema.Ticket)) {
		t.Helper()
		if err := schema.UpdateTicket(path, change); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		kept   string
		change func(t *testing.T, store string)
	}{
		"gone": {olderFollowUp, func(t *testing.T, store string) {
			if err := os.Remove(ticketPath(store, "follow-ups", "01", "older-follow-up")); err != nil {
				t.Fatal(err)
			}
		}},
		"a claimed follow-up": {olderFollowUp, func(t *testing.T, store string) {
			set(t, ticketPath(store, "follow-ups", "01", "older-follow-up"), func(tk *schema.Ticket) { tk.Status = schema.StatusClaimed })
		}},
		"a cancelled Backlog ticket": {"proj:later/01", func(t *testing.T, store string) {
			set(t, ticketPath(store, "later", "01", "backlog-ticket"), func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled })
		}},
		"another ticket at its address": {olderFollowUp, func(t *testing.T, store string) {
			if err := os.Remove(ticketPath(store, "follow-ups", "01", "older-follow-up")); err != nil {
				t.Fatal(err)
			}
			write(t, store, "follow-ups", "01", "reused", servertest.TicketOpts{CreatedAt: "2026-03-01T00:00:00Z"})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			r, judgeTicket := judging(t, seedLists(t))
			c.change(t, r.h.TicketStore)

			refusedUnchanged(t, r, judgeTicket, duplicateOf(c.kept), c.kept+" is gone or no longer")
		})
	}
}

func TestFinishSaved_ReportsAJudgeThatClosedItsFollowUp(t *testing.T) {
	r, judgeTicket := judging(t, nil)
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
