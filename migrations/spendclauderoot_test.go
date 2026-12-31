package migrations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/spendstore"
)

func claudeRootRegistry() *Registry {
	r := &Registry{}
	r.Register(Step{Name: claudeRootStepName, Append: true, Run: fillClaudeRoots})
	return r
}

// rootLine is one assistant response of request/message id n at ts.
func rootLine(n, ts string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_%s","message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":1,"output_tokens":1}}}`+"\n", ts, n, n)
}

func rootRecord(id, harness, root string) spendstore.Record {
	return spendstore.Record{ID: id, Harness: harness, Day: "2026-01-01", Root: root, Project: "proj",
		Group: "Queue", Step: "Build", Input: 3, Output: 4, Dollars: 1.25}
}

func claudeRootFixture(t *testing.T, recs ...spendstore.Record) (Env, string) {
	t.Helper()
	env, state := ledgerFixture(t)
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	st := openSpend(t, env)
	for _, r := range recs {
		if err := st.Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	st.Close()
	return env, state
}

func rootOf(t *testing.T, state, id string) spendstore.Record {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	r, ok, err := st.Get(id)
	if err != nil || !ok {
		t.Fatalf("get %s: ok=%v err=%v", id, ok, err)
	}
	return r
}

func runClaudeRoot(t *testing.T, env Env) {
	t.Helper()
	if _, _, err := claudeRootRegistry().Run(env); err != nil {
		t.Fatal(err)
	}
}

func claudeRootHome(t *testing.T, env Env) string {
	t.Helper()
	home, err := env.Dirs.Home()
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func TestClaudeRootFill_FillsOnlyRoot(t *testing.T) {
	env, state := claudeRootFixture(t, rootRecord("req_a/msg_a", spendstore.HarnessClaude, ""))
	writeTranscript(t, claudeRootHome(t, env), "sess1.jsonl", rootLine("a", "2026-01-01T10:00:00Z"))
	before := rootOf(t, state, "req_a/msg_a")
	runClaudeRoot(t, env)
	after := rootOf(t, state, "req_a/msg_a")
	if after.Root != "sess1" {
		t.Fatalf("root = %q, want sess1", after.Root)
	}
	before.Root = "sess1"
	if !reflect.DeepEqual(before, after) {
		t.Errorf("other columns changed: %+v -> %+v", before, after)
	}
}

func TestClaudeRootFill_FirstWriterWins(t *testing.T) {
	env, state := claudeRootFixture(t,
		rootRecord("req_a/msg_a", spendstore.HarnessClaude, ""),
		rootRecord("req_b/msg_b", spendstore.HarnessClaude, ""))
	home := claudeRootHome(t, env)
	writeTranscript(t, home, "zzz.jsonl", rootLine("a", "2026-01-01T09:00:00Z"), rootLine("b", "2026-01-01T09:00:00Z"))
	writeTranscript(t, home, "aaa.jsonl", rootLine("a", "2026-01-01T10:00:00Z"), rootLine("b", "2026-01-01T09:00:00Z"))
	runClaudeRoot(t, env)
	if got := rootOf(t, state, "req_a/msg_a").Root; got != "zzz" {
		t.Errorf("earlier time: root = %q, want zzz", got)
	}
	if got := rootOf(t, state, "req_b/msg_b").Root; got != "aaa" {
		t.Errorf("equal time: root = %q, want aaa", got)
	}
}

func TestClaudeRootFill_LeavesOtherRowsAlone(t *testing.T) {
	env, state := claudeRootFixture(t,
		rootRecord("req_a/msg_a", spendstore.HarnessCodex, ""),
		rootRecord("req_b/msg_b", spendstore.HarnessClaude, "kept"),
		rootRecord("req_c/msg_c", spendstore.HarnessClaude, ""))
	home := claudeRootHome(t, env)
	writeTranscript(t, home, "sess1.jsonl", rootLine("a", "2026-01-01T10:00:00Z"), rootLine("b", "2026-01-01T10:00:00Z"))
	runClaudeRoot(t, env)
	if got := rootOf(t, state, "req_a/msg_a").Root; got != "" {
		t.Errorf("codex root = %q, want empty", got)
	}
	if got := rootOf(t, state, "req_b/msg_b").Root; got != "kept" {
		t.Errorf("existing root = %q, want kept", got)
	}
	if got := rootOf(t, state, "req_c/msg_c").Root; got != "" {
		t.Errorf("no transcript: root = %q, want empty", got)
	}
}

func TestClaudeModelFill(t *testing.T) {
	kept := rootRecord("req_b/msg_b", spendstore.HarnessClaude, "")
	kept.Model = "kept"
	env, state := claudeRootFixture(t,
		rootRecord("req_a/msg_a", spendstore.HarnessClaude, ""),
		kept,
		rootRecord("req_c/msg_c", spendstore.HarnessClaude, ""),
		rootRecord("req_d/msg_d", spendstore.HarnessCodex, ""))
	home := claudeRootHome(t, env)
	writeTranscript(t, home, "sess1.jsonl", rootLine("a", "2026-01-01T10:00:00Z"),
		rootLine("b", "2026-01-01T10:00:00Z"), rootLine("d", "2026-01-01T10:00:00Z"))
	r := &Registry{}
	r.Register(Step{Name: claudeModelStepName, Append: true, Run: fillClaudeModels})
	run := func() {
		t.Helper()
		if _, _, err := r.Run(env); err != nil {
			t.Fatal(err)
		}
	}

	before := rootOf(t, state, "req_a/msg_a")
	run()
	before.Model = "claude-sonnet-4-5"
	if got := rootOf(t, state, "req_a/msg_a"); !reflect.DeepEqual(before, got) {
		t.Errorf("filled row = %+v, want %+v", got, before)
	}
	for id, want := range map[string]string{"req_b/msg_b": "kept", "req_c/msg_c": "", "req_d/msg_d": ""} {
		if got := rootOf(t, state, id).Model; got != want {
			t.Errorf("%s model = %q, want %q", id, got, want)
		}
	}
	if _, err := os.Stat(filepath.Join(state, claudeModelDoneFile)); err != nil {
		t.Fatalf("marker: %v", err)
	}

	// A transcript added later is not read while the marker is present.
	writeTranscript(t, home, "sess2.jsonl", rootLine("c", "2026-01-01T10:00:00Z"))
	run()
	if got := rootOf(t, state, "req_c/msg_c").Model; got != "" {
		t.Errorf("second run: model = %q, want empty", got)
	}
}

func TestClaudeRootFill_RerunIsNoOpAndMarkerSkipsScan(t *testing.T) {
	env, state := claudeRootFixture(t, rootRecord("req_a/msg_a", spendstore.HarnessClaude, ""))
	home := claudeRootHome(t, env)
	writeTranscript(t, home, "sess1.jsonl", rootLine("a", "2026-01-01T10:00:00Z"))
	runClaudeRoot(t, env)
	first := rootOf(t, state, "req_a/msg_a")

	// A transcript added later is not read while the marker is present.
	writeTranscript(t, home, "sess0.jsonl", rootLine("a", "2026-01-01T08:00:00Z"))
	runClaudeRoot(t, env)
	if got := rootOf(t, state, "req_a/msg_a"); !reflect.DeepEqual(first, got) {
		t.Errorf("marker present: row changed %+v -> %+v", first, got)
	}

	// Without the marker the filled row still stays as it is.
	if err := os.Remove(filepath.Join(state, claudeRootDoneFile)); err != nil {
		t.Fatal(err)
	}
	runClaudeRoot(t, env)
	if got := rootOf(t, state, "req_a/msg_a"); !reflect.DeepEqual(first, got) {
		t.Errorf("rerun changed the row %+v -> %+v", first, got)
	}
}

func TestClaudeRootFill_EarlyReturns(t *testing.T) {
	env, state := claudeRootFixture(t, rootRecord("req_a/msg_a", spendstore.HarnessClaude, ""))
	writeTranscript(t, claudeRootHome(t, env), "sess1.jsonl", rootLine("a", "2026-01-01T10:00:00Z"))

	dry := env
	dry.DryRun = true
	runClaudeRoot(t, dry)
	noState := env
	noState.StateDir = ""
	runClaudeRoot(t, noState)

	if _, err := os.Stat(filepath.Join(state, claudeRootDoneFile)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("marker written on an early return: err = %v", err)
	}
	if got := rootOf(t, state, "req_a/msg_a").Root; got != "" {
		t.Errorf("root = %q, want empty", got)
	}
}

func TestClaudeRootFill_ChunksAndMarkerLast(t *testing.T) {
	var recs []spendstore.Record
	for i := range 7 {
		recs = append(recs, rootRecord(fmt.Sprintf("req_n%d/msg_n%d", i, i), spendstore.HarnessClaude, ""))
	}
	// An id with no transcript sits among the rows and must not stall the chunks.
	recs = append(recs, rootRecord("req_n3a/msg_n3a", spendstore.HarnessClaude, ""))
	env, state := claudeRootFixture(t, recs...)
	var lines []string
	for i := range 7 {
		lines = append(lines, rootLine(fmt.Sprintf("n%d", i), "2026-01-01T10:00:00Z"))
	}
	writeTranscript(t, claudeRootHome(t, env), "sess1.jsonl", lines...)

	claudeRootChunk = 3
	t.Cleanup(func() { claudeRootChunk = 10000; afterClaudeRoot = nil })
	afterClaudeRoot = func() error {
		for i := range 7 {
			if got := rootOf(t, state, fmt.Sprintf("req_n%d/msg_n%d", i, i)).Root; got != "sess1" {
				t.Errorf("row %d filled %q before the marker", i, got)
			}
		}
		if _, err := os.Stat(filepath.Join(state, claudeRootDoneFile)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("marker exists before the last chunk finished: err = %v", err)
		}
		return nil
	}
	runClaudeRoot(t, env)
	if _, err := os.Stat(filepath.Join(state, claudeRootDoneFile)); err != nil {
		t.Errorf("marker missing after the run: %v", err)
	}
	if got := rootOf(t, state, "req_n3a/msg_n3a").Root; got != "" {
		t.Errorf("no transcript: root = %q, want empty", got)
	}
}
