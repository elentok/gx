package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// designTurn is one response of a Design's main session that runs command.
func designTurn(minute int, command string) string {
	return fmt.Sprintf(`{"type":"assistant","cwd":"/work/proj/past-design","timestamp":"2026-01-01T10:%02d:00Z","message":{"id":"m%d","model":"claude-sonnet-4-5","usage":{"input_tokens":1000,"output_tokens":100},"content":[{"type":"tool_use","id":"c%d","name":"Bash","input":{"command":%q}}]}}`+"\n",
		minute, minute, minute, command)
}

func TestBackfillDesignStatsStepReadsTranscripts(t *testing.T) {
	env, _ := ledgerFixture(t)
	env.Pass = &Pass{}
	const ticket = "---\nkind: map\nstatus: done\ndesign_step: done\n---\n"
	testutil.WriteFile(t, env.Root, "past/ticket.md", ticket)
	testutil.WriteFile(t, env.Root, "past-impl/issues/01-a.md", "---\nid: \"01\"\nstatus: done\ntype: implement\nsession_ids: [q1]\n---\nBody.\n")
	writeLedgerTranscript(t, env.Dirs, "design",
		designTurn(0, "gx agent step spec"),
		designTurn(1, "gx agent step create-tickets"),
		designTurn(2, "gx tickets set past --design-step branch"))

	dry := env
	dry.Root = filepath.Join(t.TempDir(), "copy")
	dry.DryRun = true
	testutil.WriteFile(t, dry.Root, "past/ticket.md", ticket)
	changes, err := backfillDesignStats(dry)
	if err != nil || len(changes) != 1 {
		t.Fatalf("dry run changes = %+v, err = %v, want 1", changes, err)
	}
	if got := tickets.LoadEpicTicketMD(filepath.Join(dry.Root, "past")); got.DesignStepStats == nil {
		t.Error("the dry run did not fill the copy")
	}
	if got, err := os.ReadFile(filepath.Join(env.Root, "past", "ticket.md")); err != nil || string(got) != ticket {
		t.Errorf("the dry run wrote the real map: %q, %v", got, err)
	}

	if _, err := backfillDesignStats(env); err != nil {
		t.Fatal(err)
	}
	got := tickets.LoadEpicTicketMD(filepath.Join(env.Root, "past"))
	steps := got.DesignStepStats
	if steps == nil || steps.Spec == nil || steps.Spec.Cost == 0 || steps.TicketWriting == nil || steps.TicketWriting.Cost == 0 {
		t.Errorf("steps = %+v, want the cost of spec and ticket writing", steps)
	}
	if got.DesignBuildCost == nil || *got.DesignBuildCost == 0 {
		t.Errorf("build cost = %v, want the cost of the implementation ticket", got.DesignBuildCost)
	}

	unchanged := func(when string) {
		t.Helper()
		changes, err := backfillDesignStats(env)
		if err != nil || len(changes) != 0 {
			t.Errorf("%s: changes = %+v, err = %v, want none", when, changes, err)
		}
	}
	unchanged("second run")
	// A later pass reads the disk again, where the transcripts are gone.
	home, err := env.Dirs.Home()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	env.Pass = &Pass{}
	unchanged("run without transcripts")
}
