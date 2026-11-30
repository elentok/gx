package ticketsmigrate

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/transcript"
)

// writeHomelessTranscript writes a one-turn session transcript under the test
// HOME in a project directory no worktree maps to, as a deleted worktree leaves it.
func writeHomelessTranscript(t *testing.T, id string, input int) {
	t.Helper()
	home := cmdtest.EnvValue(cmdtest.EnvFor(t), "HOME")
	line := `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":` +
		strconv.Itoa(input) + `,"output_tokens":10}}}`
	cmdtest.WriteSessionFixture(t, home, "-gone-worktree-"+id, id, []string{line})
	if matches, _ := transcript.FindByID(home, id); len(matches) != 1 {
		t.Fatalf("transcript for %s not found", id)
	}
}

func TestExecute_TicketsMigrate_RecomputesInflatedTotals(t *testing.T) {
	t.Parallel()
	e := newGrillingEnv(t)
	// One response written as two transcript lines, as Claude Code does.
	line := `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","requestId":"r1","message":{"id":"m1","model":"claude-sonnet-4-5","usage":{"input_tokens":100,"output_tokens":10}}}`
	testutil.WriteFile(t, e.root, "loop/ticket.md", "---\nstatus: open\ntotal_tokens: 440\nactual_cost: 18\n---\n")
	testutil.WriteFile(t, e.root, "loop/issues/01-a.md",
		"---\nid: \"01\"\nstatus: done\ntype: implement\ntotal_tokens: 440\nactual_cost: 18\nsession_ids: [builder]\n---\nBody.\n")
	epicTokens := func() int64 {
		t.Helper()
		epic := tickets.LoadEpicTicketMD(filepath.Join(e.root, "loop"))
		if epic.TotalTokens == nil {
			t.Fatal("epic lost its total_tokens")
		}
		return *epic.TotalTokens
	}
	for _, id := range []string{"worker", "chat", "builder"} {
		cmdtest.WriteSessionFixture(t, e.home, "-gone-worktree-"+id, id, []string{line, line})
	}
	if err := conversations.Save(e.records, conversations.Record{
		ID: "chat", Dir: "/work/gone", Harness: "claude", Ticket: "proj:mapped/01",
		Totals: &conversations.Totals{TotalTokens: 220, Cost: 9},
	}); err != nil {
		t.Fatal(err)
	}
	ticketPath := filepath.Join(e.root, "mapped", "issues", "01-a.md")
	testutil.WriteFile(t, e.root, "mapped/issues/01-a.md",
		"---\nid: \"01\"\nstatus: done\ntype: research\ntotal_tokens: 440\nactual_cost: 18\nsession_ids: [worker]\n---\nBody.\n")
	totals := func() (int64, int) {
		t.Helper()
		st, err := schema.ParseTicket(ticketPath)
		if err != nil || st.TotalTokens == nil {
			t.Fatalf("ticket totals: %v", err)
		}
		return *st.TotalTokens, e.record(t, "chat").Totals.TotalTokens
	}

	migrateGrilling(t, e, "--dry-run")
	if ticket, chat := totals(); ticket != 440 || chat != 220 {
		t.Errorf("after dry run = %d/%d, want 440/220", ticket, chat)
	}
	if got := epicTokens(); got != 440 {
		t.Errorf("epic after dry run = %d, want 440", got)
	}

	migrateGrilling(t, e)
	if ticket, chat := totals(); ticket != 220 || chat != 110 {
		t.Errorf("after migrate = %d/%d, want 220/110", ticket, chat)
	}
	if got := epicTokens(); got != 110 {
		t.Errorf("epic after migrate = %d, want its ticket's 110", got)
	}
}

func TestExecute_TicketsMigrate_BackfillsTicketTokensAndCost(t *testing.T) {
	t.Parallel()
	const prefix = "status: done\ntype: implement\n"
	id := func(name string) string { return "migrate-totals-" + t.Name() + "-" + name }
	for name, input := range map[string]int{"a1": 100, "a2": 200, "b1": 50, "p": 300, "c": 400} {
		writeHomelessTranscript(t, id(name), input)
	}

	root := t.TempDir()
	issues := cmdtest.WriteMigrateFixtureEpic(t, root, "old", map[string]string{
		"01-two-sessions.md": "---\nid: \"01\"\n" + prefix + "session_ids: [" + id("a1") + ", " + id("a2") + "]\n---\nBody.\n",
		"02-one-gone.md":     "---\nid: \"02\"\n" + prefix + "actual_cost: 0.5\nsession_ids: [" + id("b1") + ", " + id("missing") + "]\n---\nBody.\n",
		"03-no-session.md":   "---\nid: \"03\"\n" + prefix + "claimed_at: 2026-01-01T00:00:00Z\n---\nBody.\n",
		"04-commitless.md":   "---\nid: \"04\"\n" + prefix + "commitless: true\n---\nBody.\n",
		"05-parent.md":       "---\nid: \"05\"\n" + prefix + "session_ids: [" + id("p") + "]\n---\nBody.\n",
		"05a-conflict.md":    "---\nid: \"05a\"\nstatus: done\ntype: conflict-resolution\nparent: \"05\"\n---\nBody.\n",
	})
	cmdtest.WriteRunLog(t, filepath.Join(root, "old"), []string{
		`{"time":"2026-01-01T00:00:00Z","type":"conflict-resolved","ticket":"05","agent_session":"` + id("c") + `"}`,
	})
	testutil.WriteFile(t, filepath.Join(root, "old"), "ticket.md", "---\nstatus: open\n---\n")

	run := func() string {
		t.Helper()
		var stdout bytes.Buffer
		if err := runMigrate(t, []string{"tickets", "migrate", root}, cmdbase.Env{Stdout: &stdout, Stderr: &bytes.Buffer{}, Env: cmdtest.EnvFor(t)}); err != nil {
			t.Fatalf("execute: %v", err)
		}
		return stdout.String()
	}
	out := run()
	if !strings.Contains(out, "skipped: unreadable transcript") || strings.Count(out, "skipped: unreadable transcript") != 1 {
		t.Errorf("want exactly one skip note, for the unreadable ticket:\n%s", out)
	}

	load := func(name string) tickets.Ticket {
		t.Helper()
		epics, err := tickets.Load(root)
		if err != nil {
			t.Fatal(err)
		}
		for _, tk := range epics[0].Tickets {
			if strings.HasPrefix(filepath.Base(tk.FilePath()), name) {
				return tk
			}
		}
		t.Fatalf("ticket %s not found in %s", name, issues)
		return tickets.Ticket{}
	}
	for name, want := range map[string]int64{"01": 320, "04": 0, "05-": 310, "05a": 410} {
		tk := load(name)
		if tk.TotalTokens == nil || *tk.TotalTokens != want {
			t.Errorf("ticket %s tokens = %v, want %d", name, tk.TotalTokens, want)
		}
	}
	if tk := load("01"); tk.ActualCost <= 0 {
		t.Errorf("two-session ticket cost = %v, want a summed cost", tk.ActualCost)
	}
	if tk := load("02"); tk.TotalTokens != nil || tk.ActualCost != 0.5 {
		t.Errorf("ticket with a gone transcript = %v/%v, want unstamped with its old cost", tk.TotalTokens, tk.ActualCost)
	}
	if tk := load("03"); tk.TotalTokens != nil {
		t.Errorf("claimed ticket with no sessions was stamped %v", *tk.TotalTokens)
	}

	before, err := os.ReadFile(filepath.Join(issues, "01-two-sessions.md"))
	if err != nil {
		t.Fatal(err)
	}
	run()
	after, err := os.ReadFile(filepath.Join(issues, "01-two-sessions.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("rerun rewrote the ticket:\n%s\nvs\n%s", before, after)
	}
}
