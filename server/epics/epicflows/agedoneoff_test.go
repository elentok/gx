package epicflows_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketlog"
)

// startAged is rigs.StartEpicDetail with a project repo, which the ticket
// lookup needs.
func startAged(t *testing.T, setup func(store string)) (*servertest.Harness, string) {
	t.Helper()
	return rigs.StartEpicDetail(t, func(store string) {
		setup(store)
		servertest.SetProjectRepoNoAutoMerge(t, store, "proj", t.TempDir())
	})
}

func getTicketDetail(t *testing.T, h *servertest.Harness, base, address string) (int, string) {
	t.Helper()
	return servertest.WebDo(t, h, http.MethodGet, base+"/v1/tickets/detail?address="+address)
}

// finishedIssue is a one-off that finished too recently for the sweep, so only
// the test moves it.
func finishedIssue(id, extra, title string) string {
	done := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	return rigs.IssueMD(id, "done", "done_at: "+done+"\nelapsed_time: 60\nactual_cost: 1.5\n"+extra, title) +
		"\n## What to build\n\nBody of " + title + ".\n"
}

// ageOut moves a one-off and its log, if any, to the aged-out folder of month.
func ageOut(t *testing.T, projectDir, source, name string, month time.Month) {
	t.Helper()
	from := filepath.Join(projectDir, source, "issues", name)
	to := tickets.AgedOutPath(projectDir, time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC), source, name)
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	err := os.Rename(ticketlog.LogPath(from), ticketlog.LogPath(to))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestTicketDetail_AgedOutOneOffAnswersAsBeforeTheMove(t *testing.T) {
	t.Parallel()
	var projectDir string
	h, base := startAged(t, func(store string) {
		projectDir = filepath.Join(store, "proj")
		rigs.WriteEpicFiles(t, store, tickets.ArchivedOneOffsEpic, "---\nstatus: open\n---\n", map[string]string{
			"01-parent.md": finishedIssue("01", "original_address: proj:one-offs/05\n", "Parent"),
			"02-child.md":  finishedIssue("02", "parent: \"01\"\n", "Child"),
		})
		log := filepath.Join(projectDir, tickets.ArchivedOneOffsEpic, "issues", "01-parent.md")
		if _, err := ticketlog.AppendLog(log, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "Which base?", Handoff: "h"}); err != nil {
			t.Fatal(err)
		}
		start := time.Date(2026, time.January, 2, 10, 0, 0, 0, time.UTC)
		for i, kind := range []events.Type{events.IterationStarted, events.ClaimReleased} {
			ev := runlog.Event{Time: start.Add(time.Duration(i) * time.Minute), Type: string(kind), Ticket: "01"}
			if err := runlog.AppendEvent(projectDir, tickets.ArchivedOneOffsEpic, ev); err != nil {
				t.Fatal(err)
			}
		}
	})
	addresses := []string{"proj:one-offs-archived/01", "proj:one-offs/05", "proj:one-offs-archived/02"}
	before := map[string]string{}
	for _, address := range addresses {
		code, body := getTicketDetail(t, h, base, address)
		if code != http.StatusOK {
			t.Fatalf("%s before the move: %d %s", address, code, body)
		}
		before[address] = body
	}
	var parent wire.TicketDetail
	if err := json.Unmarshal([]byte(before[addresses[1]]), &parent); err != nil {
		t.Fatal(err)
	}
	if parent.Stats == nil || len(parent.Runs) != 1 || len(parent.Rounds)+len(parent.Chat) == 0 || len(parent.Related) != 1 {
		t.Fatalf("detail before the move misses stats, runs, rounds or family: %s", before[addresses[1]])
	}

	ageOut(t, projectDir, tickets.ArchivedOneOffsEpic, "01-parent.md", time.January)
	ageOut(t, projectDir, tickets.ArchivedOneOffsEpic, "02-child.md", time.February)

	for _, address := range addresses {
		if code, body := getTicketDetail(t, h, base, address); code != http.StatusOK || body != before[address] {
			t.Errorf("%s after the move: %d\n%s\nwant\n%s", address, code, body, before[address])
		}
	}
}

func TestTicketDetail_AgedOutBlockerIsDoneAndLinkable(t *testing.T) {
	t.Parallel()
	h, base := startAged(t, func(store string) {
		projectDir := filepath.Join(store, "proj")
		rigs.WriteEpicFiles(t, store, tickets.OneOffsEpic, "---\nstatus: open\n---\n", map[string]string{
			"01-gone.md": finishedIssue("01", "", "Gone"),
			"02-dep.md":  rigs.IssueMD("02", "open", "blocked_by: [\"01\"]\n", "Dep"),
		})
		rigs.WriteEpicFiles(t, store, tickets.ArchivedOneOffsEpic, "---\nstatus: open\n---\n", map[string]string{
			"03-moved.md": finishedIssue("03", "original_address: proj:one-offs/07\n", "Moved"),
		})
		rigs.WriteEpicFiles(t, store, "work", "---\nstatus: open\n---\n", map[string]string{
			"01-qualified.md": rigs.IssueMD("01", "open", "blocked_by: [\"one-offs/01\", \"one-offs-archived/03\", \"one-offs/07\"]\n", "Qualified"),
		})
		ageOut(t, projectDir, tickets.OneOffsEpic, "01-gone.md", time.January)
		ageOut(t, projectDir, tickets.ArchivedOneOffsEpic, "03-moved.md", time.February)
		// No loaded epic holds the archived blocker.
		if err := os.RemoveAll(filepath.Join(projectDir, tickets.ArchivedOneOffsEpic)); err != nil {
			t.Fatal(err)
		}
	})
	gone := wire.RelatedTicket{Relation: wire.RelationBlocker, Address: "proj:one-offs/01", Linkable: true, Title: "Gone", Status: "done"}
	moved := wire.RelatedTicket{Relation: wire.RelationBlocker, Address: "proj:one-offs-archived/03", Linkable: true, Title: "Moved", Status: "done"}
	for address, want := range map[string][]wire.RelatedTicket{
		"proj:one-offs/02": {gone},
		"proj:work/01":     {gone, moved, moved},
	} {
		code, body := getTicketDetail(t, h, base, address)
		var d wire.TicketDetail
		if code != http.StatusOK || json.Unmarshal([]byte(body), &d) != nil || !slices.Equal(d.Related, want) {
			t.Errorf("%s related = %d %+v, want %+v", address, code, d.Related, want)
		}
	}
}

func TestTicketDetail_AgedOutRefusals(t *testing.T) {
	t.Parallel()
	h, base := startAged(t, func(store string) {
		projectDir := filepath.Join(store, "proj")
		rigs.WriteEpicFiles(t, store, tickets.ArchivedOneOffsEpic, "---\nstatus: open\n---\n", map[string]string{
			"01-a.md": finishedIssue("01", "original_address: proj:one-offs/05\n", "A"),
			"02-b.md": finishedIssue("02", "original_address: proj:one-offs/05\n", "B"),
		})
		ageOut(t, projectDir, tickets.ArchivedOneOffsEpic, "01-a.md", time.January)
		ageOut(t, projectDir, tickets.ArchivedOneOffsEpic, "02-b.md", time.February)
	})
	for _, address := range []string{"proj:one-offs/05", "proj:one-offs/99"} {
		if code, body := getTicketDetail(t, h, base, address); code != http.StatusNotFound {
			t.Errorf("%s = %d %s, want 404", address, code, body)
		}
	}
}
