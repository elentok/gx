package migrations

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

func spendRegistry() *Registry {
	r := &Registry{}
	r.Register(Step{Name: spendStepName, Append: true, Run: importSpend})
	return r
}

func runSpendImport(t *testing.T, env Env) error {
	t.Helper()
	_, _, err := spendRegistry().Run(env)
	return err
}

// jsonID is the claude-usage.json id of the response ledgerTurn writes for ts, in.
func jsonID(ts string, in int) (string, string) {
	id := ts + "_" + itoa(in)
	return "req_" + id + "|msg_" + id, "req_" + id + "/msg_" + id
}

func itoa(n int) string {
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}

// writeClaudeJSON stores the old claude-usage.json: one record for q1's first
// response (transcript present) and one whose transcript is gone.
func writeClaudeJSON(t *testing.T, state string) {
	t.Helper()
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	present, _ := jsonID("2026-01-01T12:00:00Z", 1000)
	err := tokenledger.OpenClaude(state).Commit(tokenledger.ClaudeCommit{Store: "x", Responses: []tokenledger.Response{
		{ID: present, Day: "2026-01-01", Project: "proj", Group: "Interactive", Output: 10, Dollars: 1},
		{ID: "req_gone|msg_gone", Day: "2026-01-01", Project: "proj", Group: "Other", Reason: "no project file", Output: 5, Dollars: 2},
	}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestClaudeImport_ImportsWithTimeRenamesToChatAndRemovesFile(t *testing.T) {
	env, state := ledgerFixture(t)
	writeClaudeJSON(t, state)
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	s := openSpend(t, env)
	_, present := jsonID("2026-01-01T12:00:00Z", 1000)
	r, ok, err := s.Get(present)
	if err != nil || !ok {
		t.Fatalf("imported record missing: %v %v", ok, err)
	}
	if want := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC); !r.At.Equal(want) {
		t.Errorf("At = %v, want %v", r.At, want)
	}
	if r.Group != tokenledger.GroupChat {
		t.Errorf("group = %q, want Chat", r.Group)
	}
	if g, ok, _ := s.Get("req_gone/msg_gone"); !ok || g.Reason != "no project file" {
		t.Errorf("imported Other reason = %q (found %v)", g.Reason, ok)
	}
	if _, err := os.Stat(filepath.Join(state, tokenledger.ClaudeFileName)); !os.IsNotExist(err) {
		t.Errorf("claude-usage.json still there: %v", err)
	}
	sums, err := s.SumDays(spendstore.HarnessClaude, "2026-01-01", "2026-01-02")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range sums {
		if d.Group == "Interactive" {
			t.Errorf("Interactive group left: %+v", d)
		}
	}
}

// A transcript older than the backfill is not filled, so the import is the only
// writer of its model.
func TestClaudeImport_OldTranscriptRecordGetsItsModel(t *testing.T) {
	env, state := ledgerFixture(t)
	writeClaudeJSON(t, state)
	old := time.Now().AddDate(0, 0, -spendBackfillDays-1)
	if err := os.Chtimes(claudeTranscriptPath(t, env, "q1"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	_, present := jsonID("2026-01-01T12:00:00Z", 1000)
	r, _, err := openSpend(t, env).Get(present)
	if err != nil || r.Model != "claude-sonnet-4-5" {
		t.Fatalf("model = %q, %v; want claude-sonnet-4-5", r.Model, err)
	}
}

func TestClaudeImport_RecordWithoutTranscriptStaysTimelessAndDayPartial(t *testing.T) {
	env, state := ledgerFixture(t)
	writeClaudeJSON(t, state)
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	s := openSpend(t, env)
	r, ok, _ := s.Get("req_gone/msg_gone")
	if !ok || !r.At.IsZero() {
		t.Fatalf("gone record = %+v ok=%v, want timeless", r, ok)
	}
	var total int64
	days, _ := s.SumDays(spendstore.HarnessClaude, "2026-01-01", "2026-01-01")
	for _, d := range days {
		total += d.Records
	}
	if total != 3 { // gone + q1 day-one + loose day-one
		t.Errorf("day total records = %d, want 3", total)
	}
	if n := windowRecords(t, s, "2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"); n != 2 {
		t.Errorf("hourly records = %d, want 2 (timeless left out)", n)
	}
	if st, _, _ := s.Coverage(spendstore.HarnessClaude, "2026-01-01"); st != spendstore.CoveragePartial {
		t.Errorf("coverage = %q, want partial", st)
	}
	if days, _ := s.UntimedDays(); len(days) != 1 || days[0] != "2026-01-01" {
		t.Errorf("untimed days = %v", days)
	}
}

func TestClaudeImport_NoJSONStillFillsAndMarksDone(t *testing.T) {
	env, state := ledgerFixture(t)
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	if n, _ := openSpend(t, env).Count(); n != 3 {
		t.Fatalf("records = %d, want 3", n)
	}
	if _, err := os.Stat(filepath.Join(state, spendDoneFile)); err != nil {
		t.Fatalf("not marked done: %v", err)
	}
}

func TestClaudeImport_SecondRunAddsNothing(t *testing.T) {
	env, state := ledgerFixture(t)
	writeClaudeJSON(t, state)
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	s := openSpend(t, env)
	first, _ := s.Count()
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	// Even without the marker, a rerun adds no duplicate.
	if err := os.Remove(filepath.Join(state, spendDoneFile)); err != nil {
		t.Fatal(err)
	}
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.Count(); n != first {
		t.Fatalf("records after reruns = %d, want %d", n, first)
	}
}

func TestClaudeImport_CrashMidFillResumesFromFileProgress(t *testing.T) {
	env, state := ledgerFixture(t)
	boom := errors.New("boom")
	afterSpendFile = func(done int) error {
		if done == 1 {
			return boom
		}
		return nil
	}
	t.Cleanup(func() { afterSpendFile = nil })
	if err := runSpendImport(t, env); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want boom", err)
	}
	if _, err := os.Stat(filepath.Join(state, spendDoneFile)); !os.IsNotExist(err) {
		t.Fatalf("failed fill was marked done: %v", err)
	}
	s := openSpend(t, env)
	partial, _ := s.Count()
	if partial == 0 || partial >= 3 {
		t.Fatalf("records after crash = %d, want some but not all", partial)
	}
	afterSpendFile = func(int) error { return nil }
	var read int
	afterSpendFile = func(int) error { read++; return nil }
	if err := runSpendImport(t, env); err != nil {
		t.Fatal(err)
	}
	if read != 1 {
		t.Errorf("rerun read %d files, want only the unfinished 1", read)
	}
	if n, _ := s.Count(); n != 3 {
		t.Fatalf("records after rerun = %d, want 3", n)
	}
	if _, err := os.Stat(filepath.Join(state, spendDoneFile)); err != nil {
		t.Fatalf("good fill not marked: %v", err)
	}
}
