package cleanup_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
)

// dirtyFixture is a project with an Unclear row, an idle worktree with an
// uncommitted file, and a Safe row, a merged branch.
func dirtyFixture(t *testing.T) (h *servertest.Harness, wt string) {
	t.Helper()
	store := t.TempDir()
	repo, wt := testutil.TempRepoWithLinkedWorktree(t, "work")
	testutil.AmendAged(t, wt)
	testutil.AmendAged(t, repo)
	gitIn(t, repo, "branch", "merged")
	if err := testutil.AgeRepo(repo); err != nil {
		t.Fatal(err)
	}
	writeDirt(t, wt, "one")
	if err := servertest.WriteEpic(store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	return servertest.StartWithStore(t, store), wt
}

// writeDirt ages the file too: a row used recently is not listed.
func writeDirt(t *testing.T, wt, content string) {
	t.Helper()
	path := filepath.Join(wt, "dirt.txt")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := time.Parse(time.RFC3339, testutil.AgedDate)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
}

func report(t *testing.T, h *servertest.Harness) ops.CleanupReport {
	t.Helper()
	rep, err := h.Client.Reads.Cleanup(context.Background(), "proj")
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func rowWithVerdict(t *testing.T, rep ops.CleanupReport, verdict string) ops.CleanupRow {
	t.Helper()
	for _, row := range rep.Rows {
		if row.Verdict == verdict {
			return row
		}
	}
	t.Fatalf("no %s row in %+v", verdict, rep.Rows)
	return ops.CleanupRow{}
}

func advise(t *testing.T, h *servertest.Harness, req ops.CleanupAdviseRequest) ops.CleanupWriteResult {
	t.Helper()
	res, err := h.Client.Reads.AdviseCleanup(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func adviceFor(row ops.CleanupRow) ops.CleanupAdviseRequest {
	return ops.CleanupAdviseRequest{Project: "proj", Item: row.ID, Token: row.Token, Verdict: "keep", Reason: "half-done work"}
}

func TestCleanupAdvise_ShowsOnItsRowAndSurvivesARestart(t *testing.T) {
	h, _ := dirtyFixture(t)
	row := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear)

	if res := advise(t, h, adviceFor(row)); res.Refused {
		t.Fatalf("res = %+v", res)
	}

	want := ops.CleanupAdvice{Verdict: "keep", Reason: "half-done work"}
	for _, when := range []string{"at once", "after a restart"} {
		got := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear)
		if got.Advice == nil || *got.Advice != want || got.Verdict != row.Verdict || got.Parts[0].Ticked != row.Parts[0].Ticked {
			t.Errorf("%s: row = %+v, advice = %+v, want %+v", when, got, got.Advice, want)
		}
		h.Restart(t)
	}
}

func TestCleanupAdvise_AChangedRowDropsTheOldAdvice(t *testing.T) {
	h, wt := dirtyFixture(t)
	row := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear)
	if res := advise(t, h, adviceFor(row)); res.Refused {
		t.Fatalf("res = %+v", res)
	}
	if got := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear); got.Advice == nil {
		t.Fatal("advice was not recorded")
	}

	writeDirt(t, wt, "changed since the advice")
	h.Restart(t)

	if got := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear); got.Advice != nil || got.Token == row.Token {
		t.Errorf("row = %+v, advice = %+v", got, got.Advice)
	}
}

func TestCleanupAdvise_Refusals(t *testing.T) {
	h, wt := dirtyFixture(t)
	rep := report(t, h)
	row := rowWithVerdict(t, rep, ops.CleanupVerdictUnclear)
	safe := rowWithVerdict(t, rep, ops.CleanupVerdictSafe)

	tests := []struct {
		name string
		edit func(*ops.CleanupAdviseRequest)
		want string
	}{
		{"unknown row", func(r *ops.CleanupAdviseRequest) { r.Item = "proj:branch:nope" }, ops.ReasonCleanupUnknown},
		{"row not Unclear", func(r *ops.CleanupAdviseRequest) { r.Item, r.Token = safe.ID, safe.Token }, ops.ReasonCleanupNotUnclear},
		{"bad verdict", func(r *ops.CleanupAdviseRequest) { r.Verdict = "remove" }, ops.ReasonCleanupBadAdvice},
		{"empty reason", func(r *ops.CleanupAdviseRequest) { r.Reason = "  " }, ops.ReasonCleanupBadAdvice},
		// Last: it changes the worktree under the report's token.
		{"stale token", func(*ops.CleanupAdviseRequest) { writeDirt(t, wt, "changed, with no new scan") }, ops.ReasonCleanupChanged},
	}
	for _, tt := range tests {
		req := adviceFor(row)
		tt.edit(&req)

		if res := advise(t, h, req); !res.Refused || res.Reason != tt.want {
			t.Errorf("%s: res = %+v, want %s", tt.name, res, tt.want)
		}
	}
	for _, got := range report(t, h).Rows {
		if got.Advice != nil {
			t.Errorf("a refusal stored advice: %+v on %+v", got.Advice, got)
		}
	}
}

// A stale token starts a new scan, so the next report shows a token that works.
func TestCleanupAdvise_AfterAStaleTokenTheNextReportIsCurrent(t *testing.T) {
	h, wt := dirtyFixture(t)
	row := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear)
	writeDirt(t, wt, "changed, with no new scan")
	if res := advise(t, h, adviceFor(row)); res.Reason != ops.ReasonCleanupChanged {
		t.Fatalf("res = %+v", res)
	}

	fresh := rowWithVerdict(t, report(t, h), ops.CleanupVerdictUnclear)

	if res := advise(t, h, adviceFor(fresh)); res.Refused {
		t.Errorf("res = %+v", res)
	}
}

func TestCleanupAgent_ReportNamesTheLiveAgent(t *testing.T) {
	h := startAgentFixture(t, true)
	ctx := context.Background()
	if got := report(t, h).AgentTicket; got != "" {
		t.Errorf("agent ticket = %q before a press", got)
	}
	// Keeps the ticket queued, so it stays live.
	if res, err := h.Client.Queue.Pause(ctx); err != nil || res.Refused {
		t.Fatalf("pause queue: %+v, %v", res, err)
	}
	res, err := h.Client.Reads.StartCleanupAgent(ctx, ops.CleanupWriteRequest{Project: "proj"})
	if err != nil || res.Refused {
		t.Fatalf("start: %+v, %v", res, err)
	}

	got := report(t, h).AgentTicket

	if got != res.Address || !strings.HasPrefix(got, "proj:") {
		t.Errorf("agent ticket = %q, want %q", got, res.Address)
	}
	list, err := h.Client.Reads.CleanupAll(ctx)
	if err != nil {
		t.Fatal(err)
	}
	agents := map[string]string{}
	for _, p := range list.Projects {
		agents[p.Project] = p.AgentTicket
	}
	if agents["proj"] != res.Address || agents["scratch"] != "" {
		t.Errorf("list agent tickets = %v, want only proj %q", agents, res.Address)
	}
}
