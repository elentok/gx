package oneofflist_test

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	wirelist "github.com/elentok/gx/server/wire/oneofflist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

func issuePath(store, id string) string {
	return filepath.Join(store, "proj", tickets.OneOffsEpic, "issues", id+"-t"+id+".md")
}

// edit rewrites a written ticket file, for what TicketOpts cannot express.
func edit(t *testing.T, path, old, replacement string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(raw), old, replacement, 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

func ask(t *testing.T, path, summary string) {
	t.Helper()
	ev := ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: summary, Handoff: "h"}
	if _, err := ticketlog.AppendLog(path, ev); err != nil {
		t.Fatal(err)
	}
}

func byAddress(rows []wirelist.OneOffListRow) map[string]wirelist.OneOffListRow {
	out := map[string]wirelist.OneOffListRow{}
	for _, r := range rows {
		out[r.Address] = r
	}
	return out
}

func TestOneOffList_SecondLines(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	const result = "\n  \n  Shipped it.  \nMore detail."
	answer := servertest.TicketOpts{PauseReason: string(schema.PauseZeroCommit), Result: result}
	repair := servertest.TicketOpts{PauseReason: string(schema.PauseIterationError), Result: result}
	cases := []struct {
		id   string
		opts servertest.TicketOpts
		want string
	}{
		{"01", answer, "Which colour?"},
		{"02", repair, "The build broke."},
		// An open question belongs to an answer pause only.
		{"03", repair, "The build broke."},
		{"04", answer, ""},
		{"05", servertest.TicketOpts{Status: "claimed", Result: result}, ""},
		{"06", servertest.TicketOpts{Status: "claimed", Result: result}, "Shipped it."},
		{"07", servertest.TicketOpts{Status: "open", Result: result}, "Shipped it."},
		{"08", servertest.TicketOpts{Status: "done", Result: result}, "Shipped it."},
		{"09", servertest.TicketOpts{Status: "cancelled", Result: result}, "Shipped it."},
		{"10", servertest.TicketOpts{Status: "draft", Result: result}, "Shipped it."},
		{"11", servertest.TicketOpts{Status: "done"}, ""},
		// A repair pause with no legacy heading reads its log event.
		{"14", repair, "Merge conflict in blocked_by.go"},
		// With no reason text at all the row names the pause reason.
		{"15", repair, schema.PauseIterationError.Label()},
	}
	for _, c := range cases {
		write(t, store, "proj", tickets.OneOffsEpic, c.id, c.opts)
	}
	logged := ticketlog.LogEvent{Type: ticketlog.EventPauseRepair, By: "gx", Reason: "Merge conflict in blocked_by.go"}
	if _, err := ticketlog.AppendLog(issuePath(store, "14"), logged); err != nil {
		t.Fatal(err)
	}
	ask(t, issuePath(store, "01"), "Which colour?")
	for _, id := range []string{"02", "03"} {
		edit(t, issuePath(store, id), "# t"+id+"\n", "# t"+id+"\n\n"+tickets.LegacyRepairHeading+"\n\n**The build broke.**\n")
	}
	ask(t, issuePath(store, "03"), "Not this one")

	created := time.Date(2026, time.March, 1, 12, 0, 0, 0, time.UTC)
	for id, opts := range map[string]servertest.TicketOpts{
		"12": {Status: "done", Result: result},
		"13": answer,
	} {
		opts.CreatedAt = created.Format(time.RFC3339)
		write(t, store, "proj", tickets.OneOffsEpic, id, opts)
		if id == "13" {
			ask(t, issuePath(store, id), "Still there?")
			log := ticketlog.LogPath(issuePath(store, id))
			to := tickets.AgedOutPath(filepath.Join(store, "proj"), created, tickets.OneOffsEpic, "13-t13.md")
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(log, ticketlog.LogPath(to)); err != nil {
				t.Fatal(err)
			}
		}
		ageOut(t, store, "proj", tickets.OneOffsEpic, id, created)
	}

	got := byAddress(list(t, store, pendingPrompts{"proj:one-offs/05": true}))
	want := map[string]string{"12": "Shipped it.", "13": "Still there?"}
	for _, c := range cases {
		want[c.id] = c.want
	}
	for id, line := range want {
		row, ok := got["proj:one-offs/"+id]
		if !ok || row.SecondLine != line {
			t.Errorf("%s second line = %q (listed %v), want %q", id, row.SecondLine, ok, line)
		}
	}
}

func TestOneOffList_RunTimeOrClaimTime(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	const claimed = "2026-06-01T10:00:00Z"
	const recorded = 90
	cases := []struct {
		id          string
		status      string
		elapsed     int
		wantElapsed int
		wantClaimed string
	}{
		{"01", "done", recorded, recorded, ""},
		{"02", "cancelled", recorded, recorded, ""},
		{"03", "done", 0, 0, ""},
		{"04", "claimed", recorded, 0, claimed},
		{"05", "claimed", recorded, 0, ""}, // a pending prompt: Needs you
		{"06", "paused", recorded, 0, ""},
		{"07", "open", recorded, 0, ""},
		{"08", "draft", recorded, 0, ""},
	}
	for _, c := range cases {
		write(t, store, "proj", tickets.OneOffsEpic, c.id, servertest.TicketOpts{Status: c.status, ClaimedAt: claimed})
		if c.elapsed > 0 {
			edit(t, issuePath(store, c.id), "---\n", "---\nelapsed_time: "+strconv.Itoa(c.elapsed)+"\n")
		}
	}

	got := byAddress(list(t, store, pendingPrompts{"proj:one-offs/05": true}))
	for _, c := range cases {
		row := got["proj:one-offs/"+c.id]
		gotClaimed := ""
		if !row.ClaimedAt.IsZero() {
			gotClaimed = row.ClaimedAt.UTC().Format(time.RFC3339)
		}
		if row.ElapsedTime != c.wantElapsed || gotClaimed != c.wantClaimed {
			t.Errorf("%s (%s) run time %d, claimed %q; want %d, %q", c.id, c.status, row.ElapsedTime, gotClaimed, c.wantElapsed, c.wantClaimed)
		}
	}
}

func TestOneOffList_DateFallbacks(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "proj", tickets.OneOffsEpic, "01", servertest.TicketOpts{CreatedAt: "2026-02-01T00:00:00Z"})
	write(t, store, "proj", tickets.OneOffsEpic, "02", servertest.TicketOpts{Status: "done", DoneAt: "2026-05-01T00:00:00Z"})
	write(t, store, "proj", tickets.OneOffsEpic, "03", servertest.TicketOpts{Status: "cancelled", CancelledAt: "2026-03-01T00:00:00Z"})
	// Valid parts that an unreadable row must not show.
	write(t, store, "proj", tickets.OneOffsEpic, "04", servertest.TicketOpts{
		Status: "no-such-status", Type: "prompt", Parent: "01", Unique: "schedule:proj/s@m",
		CreatedAt: "2026-01-01T00:00:00Z", Result: "Hidden.",
	})
	write(t, store, "proj", tickets.OneOffsEpic, "05", servertest.TicketOpts{})
	edit(t, issuePath(store, "05"), "status: open", "status: [")
	for id, month := range map[string]time.Month{"04": time.April, "05": time.June} {
		at := time.Date(2026, month, 1, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(issuePath(store, id), at, at); err != nil {
			t.Fatal(err)
		}
	}

	rows := list(t, store, nil)
	var got []string
	for _, r := range rows {
		got = append(got, r.Address+" "+r.CreatedAt.UTC().Format(time.DateOnly))
	}
	want := []string{
		"proj:one-offs/05 2026-06-01",
		"proj:one-offs/02 2026-05-01",
		"proj:one-offs/04 2026-04-01",
		"proj:one-offs/03 2026-03-01",
		"proj:one-offs/01 2026-02-01",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("rows =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, id := range []string{"04", "05"} {
		r := byAddress(rows)["proj:one-offs/"+id]
		if r.Title != id+"-t"+id+".md" || r.Type != "" || r.Parent != "" ||
			r.SecondLine != "ticket file format is invalid" || r.Status != wirelist.OneOffListStatusNeedsYou {
			t.Errorf("unreadable row = %+v", r)
		}
	}
}

func TestOneOffList_ScheduledType(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	write(t, store, "proj", tickets.OneOffsEpic, "01", servertest.TicketOpts{Type: "prompt", Unique: "schedule:proj/nightly@another-machine"})
	write(t, store, "proj", tickets.OneOffsEpic, "02", servertest.TicketOpts{Type: "prompt", Unique: "export:schedule:x"})

	got := byAddress(list(t, store, nil))
	for id, want := range map[string]string{"01": "scheduled", "02": "prompt"} {
		if typ := got["proj:one-offs/"+id].Type; typ != want {
			t.Errorf("%s type = %q, want %q", id, typ, want)
		}
	}
}
