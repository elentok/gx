package migrations

import (
	"hash/fnv"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil"
)

func sliceTicketFile(typ, extra string, sessions string) string {
	return "---\nid: \"01\"\nstatus: done\ntype: " + typ + "\n" + extra + "session_ids: [" + sessions + "]\n---\nBody.\n"
}

func collectSlices(t *testing.T, env Env, rewrote *[]string) {
	t.Helper()
	if err := os.MkdirAll(env.StateDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := CollectClaude(ClaudeCollect{
		Dirs: env.Dirs, Roots: []string{env.Root}, StateDir: env.StateDir,
		Now: time.Date(2026, 1, 3, 0, 0, 0, 0, time.UTC), Interval: time.Hour,
		OnSliceRewrite: func(s string) { *rewrote = append(*rewrote, s) },
	})
	if err != nil {
		t.Fatal(err)
	}
}

func recordStep(t *testing.T, s *spendstore.Store, root string) []string {
	t.Helper()
	recs, err := s.RootRecords(root)
	if err != nil || len(recs) == 0 {
		t.Fatalf("%s: records = %v, %v", root, recs, err)
	}
	var steps []string
	for _, r := range recs {
		steps = append(steps, r.Step)
	}
	return steps
}

func TestClaudeCollect_SliceRecordsGetTheirTicketsStep(t *testing.T) {
	env, _ := ledgerFixture(t)
	for i, id := range []string{"f1", "vf1", "r1", "j1"} {
		writeLedgerTranscript(t, env.Dirs, id, ledgerTurn("2026-01-02T10:00:00Z", 100+i, 1))
	}
	root := env.Root
	testutil.WriteFile(t, root, "queued/issues/03-r.md", "---\nid: \"03\"\nstatus: done\ntype: code-review\n---\nBody.\n")
	testutil.WriteFile(t, root, "queued/issues/04-f.md", "---\nid: \"04\"\nstatus: done\ntype: implement\nparent: \"03\"\nsession_ids: [f1]\n---\nBody.\n")
	testutil.WriteFile(t, root, "queued/issues/05-v.md", "---\nid: \"05\"\nstatus: done\ntype: verify\n---\nBody.\n")
	testutil.WriteFile(t, root, "queued/issues/06-vf.md", "---\nid: \"06\"\nstatus: done\ntype: implement\nparent: \"05\"\nsession_ids: [vf1]\n---\nBody.\n")
	testutil.WriteFile(t, root, "one-offs/issues/03-retro.md", sliceTicketFile("evolve", "unique: \"evolve:proj/queued\"\n", "r1"))
	testutil.WriteFile(t, root, "one-offs/issues/04-j.md", sliceTicketFile("judge", "", "j1"))
	// A subagent of q1 takes the step of its parent session.
	sub := filepath.Join(filepath.Dir(claudeTranscriptPath(t, env, "q1")), "q1", "subagents", "agent-a1.jsonl")
	if err := os.MkdirAll(filepath.Dir(sub), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","timestamp":"2026-01-02T13:00:00Z","sessionId":"q1","isSidechain":true,"requestId":"req_sub","message":{"id":"msg_sub","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":1}}}` + "\n"
	if err := os.WriteFile(sub, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}

	collectOnce(t, env, false)
	s := openSpend(t, env)
	for root, want := range map[string]string{
		"q1": "implementation", "f1": "code_review_fixes", "vf1": "verify_fixes", "r1": "retro", "j1": "", "loose": "",
	} {
		for _, got := range recordStep(t, s, root) {
			if got != want {
				t.Errorf("%s step = %q, want %q", root, got, want)
			}
		}
	}
	if r, ok, _ := s.Get("req_sub/msg_sub"); !ok || r.Step != "implementation" {
		t.Errorf("subagent record = %+v, ok=%v, want step implementation", r, ok)
	}
}

func TestClaudeCollect_SliceStepRewrittenWhenSessionIDArrivesLate(t *testing.T) {
	env, _ := ledgerFixture(t)
	testutil.WriteFile(t, env.Root, "queued/issues/01-a.md", sliceTicketFile("code-review", "", ""))
	var rewrote []string
	collectSlices(t, env, &rewrote)
	s := openSpend(t, env)
	if got := recordStep(t, s, "q1"); got[0] != spendstore.StepNone {
		t.Fatalf("before evidence step = %q, want none", got[0])
	}
	old := spendstore.Record{ID: "old1", Harness: spendstore.HarnessClaude, At: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), Day: "2026-01-01", Root: "q1", Group: "Queue", Step: spendstore.StepOld}
	if err := s.Upsert(old); err != nil {
		t.Fatal(err)
	}

	testutil.WriteFile(t, env.Root, "queued/issues/01-a.md", sliceTicketFile("code-review", "", "q1"))
	rewrote = nil
	collectSlices(t, env, &rewrote)
	if len(rewrote) != 1 || rewrote[0] != "q1" {
		t.Errorf("rewrote %v, want [q1]", rewrote)
	}
	for _, r := range mustRecords(t, s, "q1") {
		want := "code_review"
		if r.ID == "old1" {
			want = spendstore.StepOld
		}
		if r.Step != want {
			t.Errorf("%s step = %q, want %q", r.ID, r.Step, want)
		}
	}

	rewrote = nil
	collectSlices(t, env, &rewrote)
	if len(rewrote) != 0 {
		t.Errorf("idle pass rewrote %v, want none", rewrote)
	}
}

func TestFingerprint_MatchesTheStoredProgressFormula(t *testing.T) {
	ids := []string{"a", "b"}
	h := fnv.New64a()
	h.Write([]byte("a\nb"))
	want := spendstore.FileProgress{Size: 2, ModTime: time.Unix(0, 0), Offset: int64(h.Sum64() >> 1)}
	got := fingerprint(ids)
	if got.progress() != want {
		t.Errorf("progress = %+v, want %+v", got.progress(), want)
	}
	if got != fingerprint([]string{"a", "b"}) {
		t.Error("the same ids gave different values")
	}
	for _, other := range [][]string{{"b", "a"}, {"a"}} {
		if got == fingerprint(other) {
			t.Errorf("fingerprint(%v) equals fingerprint(%v)", other, ids)
		}
	}
}

func mustRecords(t *testing.T, s *spendstore.Store, root string) []spendstore.RootRecord {
	t.Helper()
	recs, err := s.RootRecords(root)
	if err != nil {
		t.Fatal(err)
	}
	return recs
}
