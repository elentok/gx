package migrations

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/testutil"
)

func TestTotalsStepsShareOneTranscriptListingPerPass(t *testing.T) {
	env, _ := ledgerFixture(t)
	env.Pass = &Pass{}
	changes, err := backfillTicketTotals(env)
	if err != nil || len(changes) == 0 {
		t.Fatalf("first project: changes = %v, %v; want q1's ticket stamped", changes, err)
	}

	// Written after the pass listed the folders, so only a second listing sees it.
	writeLedgerTranscript(t, env.Dirs, "late", ledgerTurn("2026-01-01T12:00:00Z", 1000, 10))
	other := filepath.Join(t.TempDir(), "other")
	testutil.WriteFile(t, other, "project.json", `{}`)
	recDir, err := conversations.DirIn(env.Dirs)
	if err != nil {
		t.Fatal(err)
	}
	rec := conversations.Record{ID: "late", Dir: "/work/late", Harness: "claude", Ticket: "other:queued/01",
		Totals: &conversations.Totals{TotalTokens: 1_000_000, Cost: 100}}
	if err := conversations.Save(recDir, rec); err != nil {
		t.Fatal(err)
	}
	env.Root, env.LookupRoot, env.DryRun = other, other, true

	changes, err = recomputeSessionTotals(env)
	if err != nil || len(changes) != 0 {
		t.Errorf("same pass: changes = %v, %v; want none, the folders are not listed again", changes, err)
	}

	env.Pass = &Pass{}
	changes, err = recomputeSessionTotals(env)
	if err != nil || len(changes) != 1 {
		t.Errorf("new pass: changes = %v, %v; want the conversation lowered", changes, err)
	}
}
