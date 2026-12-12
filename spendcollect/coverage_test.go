package spendcollect_test

import (
	"bytes"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
)

func coverageOf(t *testing.T, st *spendstore.Store) map[string]spendcollect.DayCoverage {
	t.Helper()
	days, err := spendcollect.Coverage(st, "2026-03-04", "2026-03-09")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]spendcollect.DayCoverage{}
	for _, d := range days {
		out[d.Day] = d
	}
	return out
}

func claudeRecord(id string, at time.Time, day string) spendstore.Record {
	return spendstore.Record{ID: id, Harness: spendstore.HarnessClaude, At: at, Day: day, Root: "r", Project: "p", Group: "Chat", Input: 1}
}

func TestCoverageCodexBoundaryAndRealZeroDay(t *testing.T) {
	f := newFixture(t)
	f.write("sessions/a.jsonl", metaLine("a", "", false), turn("gpt-5.5"), tc(time.Second, 10, 1, 10, 1))
	f.fill()

	got := coverageOf(t, f.st)
	if got["2026-03-05"].Codex != spendstore.CoverageUnavailable {
		t.Errorf("day before the first rollout = %q, want unavailable", got["2026-03-05"].Codex)
	}
	for _, d := range []string{"2026-03-06", "2026-03-07", "2026-03-09"} {
		if got[d].Codex != spendstore.CoverageObserved {
			t.Errorf("%s codex = %q, want observed", d, got[d].Codex)
		}
	}
}

func TestCoverageCodexUnreadableRolloutIsPartialAndLogged(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	f := newFixture(t)
	f.write("sessions/a.jsonl", metaLine("a", "", false), turn("gpt-5.5"), tc(time.Second, 10, 1, 10, 1))
	f.write("archived_sessions/rollout-2026-03-08T10-00-00-bad.jsonl.zst", "not zstd at all")
	f.fill()

	got := coverageOf(t, f.st)
	if got["2026-03-07"].Codex != spendstore.CoverageObserved {
		t.Errorf("untouched day = %q, want observed", got["2026-03-07"].Codex)
	}
	if got["2026-03-08"].Codex != spendstore.CoveragePartial {
		t.Errorf("day of the unreadable rollout = %q, want partial", got["2026-03-08"].Codex)
	}
	if !strings.Contains(logs.String(), "unreadable") || !strings.Contains(logs.String(), "bad.jsonl.zst") {
		t.Errorf("error not logged: %q", logs.String())
	}
}

func TestCoverageClaudeNoTimeRecordIsPartialAndNeighbourKeepsState(t *testing.T) {
	f := newFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(f.st.Upsert(claudeRecord("untimed", time.Time{}, "2026-03-05")))
	must(f.st.Upsert(claudeRecord("timed", t0, "2026-03-06")))
	must(f.st.SetCoverage(spendstore.HarnessClaude, "2026-03-07", spendstore.CoveragePartial))
	// A later write of the day's coverage must not hide the untimed record.
	must(f.st.SetCoverage(spendstore.HarnessClaude, "2026-03-05", spendstore.CoverageObserved))

	got := coverageOf(t, f.st)
	want := map[string]string{
		"2026-03-04": spendstore.CoverageUnavailable,
		"2026-03-05": spendstore.CoveragePartial,
		"2026-03-06": spendstore.CoverageObserved,
		"2026-03-07": spendstore.CoveragePartial,
	}
	for d, w := range want {
		if got[d].Claude != w {
			t.Errorf("%s claude = %q, want %q", d, got[d].Claude, w)
		}
	}
}

func TestCoverageHoldsAfterRestartAndSecondFillWritesNothing(t *testing.T) {
	path := filepath.Join(t.TempDir(), spendstore.FileName)
	open := func() *spendstore.Store {
		st, err := spendstore.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Close() })
		return st
	}
	f := newFixture(t)
	f.st = open()
	f.write("sessions/a.jsonl", metaLine("a", "", false), turn("gpt-5.5"), tc(time.Second, 10, 1, 10, 1))
	f.write("archived_sessions/rollout-2026-03-08T10-00-00-bad.jsonl.zst", "not zstd at all")
	f.fill()
	first := coverageOf(t, f.st)
	if first["2026-03-08"].Codex != spendstore.CoveragePartial {
		t.Fatalf("before restart 2026-03-08 = %q, want partial", first["2026-03-08"].Codex)
	}
	stored, err := f.st.Coverages(spendstore.HarnessCodex, "2000-01-01", "2100-01-01")
	if err != nil {
		t.Fatal(err)
	}
	count := f.count()
	f.st.Close()

	f.st = open()
	f.fill()
	again := coverageOf(t, f.st)
	for d, c := range first {
		if again[d] != c {
			t.Errorf("%s changed after restart: %+v then %+v", d, c, again[d])
		}
	}
	after, err := f.st.Coverages(spendstore.HarnessCodex, "2000-01-01", "2100-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(stored) || f.count() != count {
		t.Errorf("second fill changed rows: coverage %d -> %d, records %d -> %d", len(stored), len(after), count, f.count())
	}
}
