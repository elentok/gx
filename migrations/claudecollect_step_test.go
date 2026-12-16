package migrations

import (
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
)

func stepTurn(ts, id string, sidechain bool) string {
	extra := ""
	if sidechain {
		extra = `"sessionId":"m1","isSidechain":true,`
	}
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,%s"requestId":"req_%s","message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":1}}}`+"\n", ts, extra, id, id)
}

func seedStepReports(t *testing.T, env Env, reports ...spendstore.StepReport) *spendstore.Store {
	t.Helper()
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	s := openSpend(t, env)
	for _, r := range reports {
		if err := s.AddStepReport(r); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// m1 is a Design session (map epic ticket). Records are stored at their own
// time, however late they are collected.
func TestClaudeCollect_DesignRecordGetsStepReportedAtItsOwnTime(t *testing.T) {
	env, _ := ledgerFixture(t)
	home, _ := env.Dirs.Home()
	writeTranscript(t, home, "m1.jsonl",
		stepTurn("2026-01-02T09:00:00Z", "before", false),
		stepTurn("2026-01-02T11:00:00Z", "t2", false),
		stepTurn("2026-01-02T13:00:00Z", "t4", false),
		stepTurn("2026-01-02T11:30:00Z", "t2sub", true))
	s := seedStepReports(t, env,
		spendstore.StepReport{Conversation: "m1", At: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC), Step: "spec"},
		spendstore.StepReport{Conversation: "m1", At: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC), Step: "branch"})
	collectOnce(t, env, false)
	for id, want := range map[string]string{
		"req_before/msg_before": spendstore.StepNone,
		"req_t2/msg_t2":         "spec",
		"req_t2sub/msg_t2sub":   "spec",
		"req_t4/msg_t4":         spendstore.StepNone,
	} {
		r, ok, err := s.Get(id)
		if err != nil || !ok {
			t.Fatalf("%s: get = %v, %v", id, ok, err)
		}
		if r.Group != "Design" || r.Step != want {
			t.Errorf("%s: group %q step %q, want Design step %q", id, r.Group, r.Step, want)
		}
	}
}

func TestClaudeCollect_UnmappableReportGivesNoStep(t *testing.T) {
	env, _ := ledgerFixture(t)
	home, _ := env.Dirs.Home()
	writeTranscript(t, home, "m1.jsonl", stepTurn("2026-01-02T11:00:00Z", "a", false))
	s := seedStepReports(t, env,
		spendstore.StepReport{Conversation: "m1", At: time.Date(2026, 1, 2, 10, 0, 0, 0, time.UTC), Step: "no-such-step"})
	collectOnce(t, env, false)
	r, ok, err := s.Get("req_a/msg_a")
	if err != nil || !ok || r.Step != spendstore.StepNone {
		t.Fatalf("record = %+v, %v, %v; want no step", r, ok, err)
	}
}
