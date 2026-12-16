package migrations

import (
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
)

const claimAgentPath = ".claude/projects/p/m1/subagents/agent-c1.jsonl"

func collectCounting(t *testing.T, env Env, now time.Time) []string {
	t.Helper()
	var scanned []string
	_, err := CollectClaude(ClaudeCollect{
		Dirs: env.Dirs, Roots: []string{env.Root}, StateDir: env.StateDir, Now: now, Interval: time.Hour,
		OnDesignScan: func(root string) { scanned = append(scanned, root) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return scanned
}

// claimFixture collects Design m1 under the reported step "spec" with a
// subagent whose kind is not known yet, and returns the store.
func claimFixture(t *testing.T, reports ...spendstore.StepReport) (Env, string, *spendstore.Store) {
	t.Helper()
	env, _ := ledgerFixture(t)
	home, _ := env.Dirs.Home()
	writeTranscript(t, home, "m1.jsonl", stepTurn("2026-01-02T11:00:00Z", "main", false))
	testutil.WriteFile(t, home, claimAgentPath, stepTurn("2026-01-02T11:30:00Z", "claim", true))
	reports = append([]spendstore.StepReport{{Conversation: "m1", At: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC), Step: "spec"}}, reports...)
	s := seedStepReports(t, env, reports...)
	return env, home, s
}

func stepOf(t *testing.T, s *spendstore.Store, id string) spendstore.Record {
	t.Helper()
	r, ok, err := s.Get(id)
	if err != nil || !ok {
		t.Fatalf("%s: get = %v, %v", id, ok, err)
	}
	return r
}

func TestClaudeCollect_ClaimCheckEvidenceMovesRecordOnceAndOnlyItsStep(t *testing.T) {
	env, home, s := claimFixture(t)
	collectOnce(t, env, false)
	before := stepOf(t, s, "req_claim/msg_claim")
	if before.Step != "spec" {
		t.Fatalf("before evidence step = %q, want spec", before.Step)
	}
	testutil.WriteFile(t, home, ".claude/projects/p/m1/subagents/agent-c1.meta.json", `{"description":"claim check pass 1"}`)
	testutil.WriteFile(t, home, claimAgentPath, stepTurn("2026-01-02T11:30:00Z", "claim", true)+stepTurn("2026-01-02T11:40:00Z", "claim2", true))
	collectOnce(t, env, false)
	after := stepOf(t, s, "req_claim/msg_claim")
	if after.Step != "claim_check" {
		t.Errorf("step = %q, want claim_check", after.Step)
	}
	if main := stepOf(t, s, "req_main/msg_main"); main.Step != "spec" {
		t.Errorf("main step = %q, want spec", main.Step)
	}
	after.Step = before.Step
	if after != before {
		t.Errorf("record changed beyond step:\n got %+v\nwant %+v", after, before)
	}
	testutil.WriteFile(t, home, claimAgentPath, stepTurn("2026-01-02T11:30:00Z", "claim", true)+stepTurn("2026-01-02T11:40:00Z", "claim2", true)+stepTurn("2026-01-02T11:50:00Z", "claim3", true))
	collectOnce(t, env, false)
	if got := stepOf(t, s, "req_claim/msg_claim"); got.Step != "claim_check" {
		t.Errorf("third collect step = %q, want claim_check", got.Step)
	}
}

func TestClaudeCollect_DesignScannedOnlyWhenItsTranscriptGrew(t *testing.T) {
	env, home, _ := claimFixture(t)
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	if got := collectCounting(t, env, now); len(got) != 1 || got[0] != "m1" {
		t.Fatalf("first collect scanned %v, want [m1]", got)
	}
	if got := collectCounting(t, env, now.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("idle collect scanned %v, want none", got)
	}
	testutil.WriteFile(t, home, claimAgentPath, stepTurn("2026-01-02T11:30:00Z", "claim", true)+stepTurn("2026-01-02T11:40:00Z", "more", true))
	if got := collectCounting(t, env, now.Add(2*time.Hour)); len(got) != 1 || got[0] != "m1" {
		t.Fatalf("grown collect scanned %v, want [m1]", got)
	}
}

func TestClaudeCollect_AfterBranchOnlyASpecWriterRunRescans(t *testing.T) {
	env, home, _ := claimFixture(t, spendstore.StepReport{Conversation: "m1", At: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC), Step: "branch"})
	now := time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC)
	collectCounting(t, env, now)
	testutil.WriteFile(t, home, claimAgentPath, stepTurn("2026-01-02T11:30:00Z", "claim", true)+stepTurn("2026-01-02T11:40:00Z", "more", true))
	if got := collectCounting(t, env, now.Add(time.Hour)); len(got) != 0 {
		t.Fatalf("growth after branch scanned %v, want none", got)
	}
	testutil.WriteFile(t, home, ".claude/projects/p/m1/subagents/agent-c1.meta.json", `{"description":"Draft the design spec"}`)
	testutil.WriteFile(t, home, claimAgentPath, stepTurn("2026-01-02T11:30:00Z", "claim", true)+stepTurn("2026-01-02T11:40:00Z", "more", true)+stepTurn("2026-01-02T11:50:00Z", "again", true))
	if got := collectCounting(t, env, now.Add(2*time.Hour)); len(got) != 1 {
		t.Fatalf("spec writer growth scanned %v, want one scan", got)
	}
}
