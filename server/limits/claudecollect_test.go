package limits_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

// collectDay is a local day well before the legacy tests' days.
var collectDay = time.Date(2026, 3, 10, 0, 0, 0, 0, time.Local)

func collectTurn(at time.Time, id string, in, out int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_%s","message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":%d}}}`+"\n",
		at.UTC().Format(time.RFC3339), id, id, in, out)
}

func writeCollect(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var s string
	for _, l := range lines {
		s += l
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func collectedDays(t *testing.T, f *sessionFixture, from, to time.Time) []tokenledger.ClaudeDay {
	t.Helper()
	days, err := tokenledger.OpenClaude(f.h.StateDir).Range(f.h.Env("HOME"), from.Format(tokenledger.DayLayout), to.Format(tokenledger.DayLayout), time.Local)
	if err != nil {
		t.Fatal(err)
	}
	return days
}

func TestClaudeCollect_NewRootChildAndMoreCompleteCopy(t *testing.T) {
	f := newSessionFixture(t)
	home := f.h.Env("HOME")
	root := transcript.PathIn(home, "/work/r1", "r1")
	child := filepath.Join(filepath.Dir(root), "r1", "subagents", "agent-a.jsonl")
	at := collectDay.Add(10 * time.Hour)

	f.h.Server.Limits().PollTokensAt(collectDay)
	writeCollect(t, root, collectTurn(at, "a", 1000, 10))
	f.h.Server.Limits().PollTokensAt(collectDay.Add(time.Minute))
	got := collectedDays(t, f, collectDay, collectDay)[0]
	if len(got.Buckets) != 1 || got.Buckets[0].Input != 1000 || got.Buckets[0].Output != 10 || got.Buckets[0].Dollars <= 0 {
		t.Fatalf("new root = %+v", got.Buckets)
	}

	// A child response joins its root's bucket once, however often it is polled.
	writeCollect(t, child, collectTurn(at.Add(time.Minute), "c", 500, 5))
	for i := range 2 {
		f.h.Server.Limits().PollTokensAt(collectDay.Add(time.Duration(2+i) * time.Minute))
	}
	got = collectedDays(t, f, collectDay, collectDay)[0]
	if len(got.Buckets) != 1 || got.Buckets[0].Input != 1500 || got.Buckets[0].Output != 15 {
		t.Fatalf("with child = %+v", got.Buckets)
	}

	// A more complete copy replaces the earlier contribution.
	writeCollect(t, root, collectTurn(at, "a", 1000, 40))
	f.h.Server.Limits().PollTokensAt(collectDay.Add(5 * time.Minute))
	got = collectedDays(t, f, collectDay, collectDay)[0]
	if got.Buckets[0].Input != 1500 || got.Buckets[0].Output != 45 {
		t.Fatalf("replaced = %+v", got.Buckets)
	}

	// Pruned sources keep their saved usage across a restart.
	if err := os.RemoveAll(filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	f.h.Restart(t)
	f.h.Server.Limits().PollTokensAt(collectDay.Add(6 * time.Minute))
	got = collectedDays(t, f, collectDay, collectDay)[0]
	if got.Buckets[0].Input != 1500 || got.Buckets[0].Output != 45 {
		t.Fatalf("after prune and restart = %+v", got.Buckets)
	}
}

func TestClaudeCollect_QuietDayObservedZeroAndInterruptionIncomplete(t *testing.T) {
	f := newSessionFixture(t)
	home := f.h.Env("HOME")
	l := f.h.Server.Limits()
	// The poll interval is an hour: hourly polls across the day observe it.
	for h := 0; h <= 24; h++ {
		l.PollTokensAt(collectDay.Add(time.Duration(h) * time.Hour))
	}
	days := collectedDays(t, f, collectDay, collectDay.AddDate(0, 0, 1))
	if days[0].Coverage != tokenledger.CoverageObserved || len(days[0].Buckets) != 0 {
		t.Fatalf("quiet day = %+v", days[0])
	}

	// The server was down for twelve hours; a rescan recovers the usage.
	next := collectDay.AddDate(0, 0, 1)
	writeCollect(t, transcript.PathIn(home, "/work/r2", "r2"), collectTurn(next.Add(6*time.Hour), "d", 70, 7))
	l.PollTokensAt(next.Add(12 * time.Hour))
	days = collectedDays(t, f, next, next)
	if len(days[0].Buckets) != 1 || days[0].Buckets[0].Input != 70 || days[0].Coverage != tokenledger.CoveragePartial {
		t.Fatalf("interrupted day = %+v", days[0])
	}

	// Later polls do not cover the interruption, and a restart keeps the evidence.
	l.PollTokensAt(next.Add(13 * time.Hour))
	f.h.Restart(t)
	f.h.Server.Limits().PollTokensAt(next.Add(14 * time.Hour))
	days = collectedDays(t, f, collectDay, next)
	if days[0].Coverage != tokenledger.CoverageObserved || days[1].Coverage != tokenledger.CoveragePartial || days[1].Buckets[0].Input != 70 {
		t.Fatalf("after restart = %+v", days)
	}
}
