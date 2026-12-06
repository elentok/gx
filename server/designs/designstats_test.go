package designs_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

func stampDesignStats(c *server.Config) { c.StampDesignStats = true }

type jsonObj = map[string]any

// seedDesignTranscript writes a session of the map's design worktree that goes
// through spec, a claim check, review and ticket writing, ten seconds each, and
// returns its path.
func (f designsFixture) seedDesignTranscript(t *testing.T) string {
	t.Helper()
	at := func(sec int) string {
		return time.Date(2026, 12, 1, 10, 0, sec, 0, time.UTC).Format(time.RFC3339Nano)
	}
	response := func(sec int, id, command string) jsonObj {
		content := []jsonObj{}
		if command != "" {
			content = append(content, jsonObj{"type": "tool_use", "id": "call-" + id, "name": "Bash", "input": jsonObj{"command": command}})
		}
		return jsonObj{"type": "assistant", "timestamp": at(sec), "message": jsonObj{
			"id": id, "model": "claude-sonnet-5", "content": content,
			"usage": jsonObj{"input_tokens": 1000, "output_tokens": 100},
		}}
	}
	write := func(path string, lines ...jsonObj) {
		var b strings.Builder
		for _, l := range lines {
			raw, err := json.Marshal(l)
			if err != nil {
				t.Fatal(err)
			}
			b.Write(raw)
			b.WriteByte('\n')
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(f.h.Env("HOME"), ".claude", "projects", "slug")
	main := filepath.Join(dir, "design-session.jsonl")
	write(main,
		jsonObj{"type": "user", "timestamp": at(0), "cwd": "/code/proj/map-design", "message": jsonObj{"content": "go"}},
		response(10, "spec", "gx agent step spec"),
		response(20, "review", "gx tickets set map --design-step review"),
		response(30, "writing", "gx agent step create-tickets"),
		response(40, "end", ""),
	)
	sub := filepath.Join(dir, "design-session", "subagents", "claim")
	write(sub+".jsonl", response(12, "claim", ""), response(15, "claim2", ""))
	write(sub+".meta.json", jsonObj{"description": "claim check pass 1"})
	return main
}

func (f designsFixture) mapEpic() tickets.Epic {
	return tickets.LoadEpicTicketMD(filepath.Join(f.h.TicketStore, "proj", "map"))
}

// rescan makes the server read the store now.
func (f designsFixture) rescan(t *testing.T) {
	t.Helper()
	if err := f.h.Client.Tickets.Changed(f.ctx, "proj:map"); err != nil {
		t.Fatal(err)
	}
}

// moveStep sets the map's design_step as `gx tickets set` does, then rescans.
func (f designsFixture) moveStep(t *testing.T, step string) {
	t.Helper()
	if err := epicstamp.OverwriteEpicFields(filepath.Join(f.h.TicketStore, "proj", "map"), map[string]any{"design_step": step}); err != nil {
		t.Fatal(err)
	}
	f.rescan(t)
}

// stamped waits for the n-th stamp and returns the map.
func (f designsFixture) stamped(t *testing.T, n int) tickets.Epic {
	t.Helper()
	f.waitForLog(t, `"design stats stamped"`, n)
	return f.mapEpic()
}

func assertStats(t *testing.T, got *schema.DesignStepStats) {
	t.Helper()
	if got == nil {
		t.Fatal("design_step_stats is not stamped")
	}
	for name, step := range map[string]*schema.DesignStepStat{
		"spec": got.Spec, "claim_check": got.ClaimCheck, "review": got.Review, "ticket_writing": got.TicketWriting,
	} {
		if step == nil || step.Seconds == nil || step.Cost <= 0 || step.Tokens <= 0 {
			t.Errorf("%s = %+v, want seconds, cost and tokens", name, step)
		}
	}
}

func TestDesignStats_MovesStampAndKeepSavedValues(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "spec", stampDesignStats)
	// A cost saved under an older price table, which a stamp must replace.
	const oldCost = 999.0
	if err := epicstamp.OverwriteEpicFields(filepath.Join(f.h.TicketStore, "proj", "map"), map[string]any{
		"design_step_stats": schema.DesignStepStats{Spec: &schema.DesignStepStat{Cost: oldCost, Tokens: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	f.rescan(t)
	transcript := f.seedDesignTranscript(t)

	f.moveStep(t, "review")
	first := f.stamped(t, 1)
	assertStats(t, first.DesignStepStats)
	if first.DesignGxVersion == "" {
		t.Error("design_gx_version is not stamped")
	}
	if got := first.DesignStepStats.Spec; got != nil && got.Cost == oldCost {
		t.Errorf("spec cost = %v, the old saved one", got.Cost)
	}

	if err := epicstamp.OverwriteEpicFields(filepath.Join(f.h.TicketStore, "proj", "map"), map[string]any{
		"design_gx_version": "v-first",
		"design_step_stats": schema.DesignStepStats{Spec: &schema.DesignStepStat{Cost: oldCost, Tokens: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	f.moveStep(t, "grill-findings")
	second := f.stamped(t, 2)
	assertStats(t, second.DesignStepStats)
	if second.DesignGxVersion != "v-first" {
		t.Errorf("design_gx_version = %q, want the first one kept", second.DesignGxVersion)
	}
	if got := second.DesignStepStats.Spec; got == nil || got.Cost == oldCost {
		t.Errorf("spec = %+v, want it overwritten", got)
	}

	if err := os.Remove(transcript); err != nil {
		t.Fatal(err)
	}
	f.moveStep(t, "create-tickets")
	assertStats(t, f.stamped(t, 3).DesignStepStats)
}

func TestDesignStats_StampAndKeepWriterStatsAndFaults(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "spec", stampDesignStats)
	f.rescan(t)
	main := f.seedDesignTranscript(t)
	writer := filepath.Join(strings.TrimSuffix(main, ".jsonl"), "subagents", "writer")
	mapDir := filepath.Join(f.h.TicketStore, "proj", "map")
	progress := filepath.Join(mapDir, "drafts", "manifest.progress.json")
	pass := filepath.Join(mapDir, "claim-check", "pass-1.md")
	for path, content := range map[string]string{
		writer + ".jsonl": `{"type":"assistant","timestamp":"2026-12-01T10:00:32Z","message":{"id":"w1","model":"claude-sonnet-5",` +
			`"content":[],"usage":{"input_tokens":1000,"output_tokens":100}}}` + "\n",
		writer + ".meta.json": `{"description":"writer 1"}`,
		progress:              `{"refusals":0,"tickets":[{"slug":"a","writer":1,"state":"written"}]}`,
		pass:                  "## C1: wrong\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(e tickets.Epic, wrongClaims int) {
		t.Helper()
		if len(e.DesignWriterStats) != 1 {
			t.Fatalf("design_writer_stats = %+v, want one writer", e.DesignWriterStats)
		}
		w := e.DesignWriterStats[0]
		if w.Writer != 1 || w.Tickets == nil || *w.Tickets != 1 || w.Seconds == nil || w.Cost == nil ||
			w.PeakContext == nil || w.ToolCalls == nil || *w.ToolCalls != 0 {
			t.Errorf("writer = %+v, want writer 1, 1 ticket and every number, 0 tool calls", w)
		}
		got, err := json.Marshal(e.DesignFaults)
		if err != nil {
			t.Fatal(err)
		}
		want := fmt.Sprintf(`{"failed_writers":0,"restarted_writers":0,"refused_hand_ins":0,"wrong_claims":%d}`, wrongClaims)
		if string(got) != want {
			t.Errorf("design_faults = %s, want %s", got, want)
		}
	}

	f.moveStep(t, "review")
	check(f.stamped(t, 1), 1)

	// Without the progress file, its counts have no source; the claim check does.
	if err := os.Remove(progress); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pass, []byte("## C1: wrong\n## C2: wrong\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.moveStep(t, "grill-findings")
	check(f.stamped(t, 2), 2)

	for _, path := range []string{main, writer + ".jsonl", pass} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	f.moveStep(t, "create-tickets")
	check(f.stamped(t, 3), 2)
}

func TestDesignStats_SessionExitStamps(t *testing.T) {
	t.Parallel()
	f := startDesignsAt(t, "spec", stampDesignStats)
	// Stamp skips a map no rescan has seen; without this the session can exit
	// before the start-up rescan and nothing is ever stamped.
	f.rescan(t)
	res := f.open(t, "proj:map", false)
	if res.Refused || res.Session == nil {
		t.Fatalf("open = %+v", res)
	}
	f.seedDesignTranscript(t)
	f.stop(t, res.Session.ID)
	assertStats(t, f.stamped(t, 1).DesignStepStats)
}

func TestDesignStats_ServerStartStampsNothingOnAnOldDesign(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "map-impl", "01", "first", "")
	if err := os.WriteFile(filepath.Join(store, "proj", "map", "ticket.md"), []byte("---\nkind: map\ndesign_step: branch\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := startDesignsIn(t, store, stampDesignStats)
	f.rescan(t)
	f.seedDesignTranscript(t)

	f.moveStep(t, "done")
	f.waitForLog(t, `"design stats skipped"`, 1)
	if e := f.mapEpic(); e.DesignStepStats != nil || e.DesignGxVersion != "" {
		t.Errorf("old Design stamped: version %q, stats %+v", e.DesignGxVersion, e.DesignStepStats)
	}
}
