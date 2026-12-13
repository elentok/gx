package limitsflows

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tokenledger"
)

// fillRunning starts the fill shape: the import runs at the start, and the
// 1-second poll then fills Codex. It returns once the Codex weekly total is
// whole.
func fillRunning(t *testing.T) *running {
	t.Helper()
	r := startWith(t, "spend-page", nil, "--shape", "fill")
	r.waitMigrated(t)
	want := limitseed.CodexSeed(time.Now()).Expected().Dollars
	waitUntil(t, "the Codex fill", func() bool {
		return closeTo(window(t, r.spend(t), wire.LimitIDCodexWeekly).Total, want)
	})
	return r
}

func window(t *testing.T, s statsspend.Spend, id string) statsspend.Window {
	t.Helper()
	for _, w := range s.Windows {
		if w.LimitID == id {
			return w
		}
	}
	t.Fatalf("no %s window in %v", id, windowIDs(s))
	return statsspend.Window{}
}

// spendDB opens the server's spend file for one read.
func spendDB(t *testing.T, r *running) *spendstore.Store {
	t.Helper()
	s, err := spendstore.Open(filepath.Join(r.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func recordCount(t *testing.T, r *running) int {
	t.Helper()
	n, err := spendDB(t, r).Count()
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// claudeDollarsIn is the dollars of the seed's unique Claude responses that
// start inside the window: the copy with the most output is the payload and the
// earliest copy sets the time. A line without a request ID counts nothing.
func claudeDollarsIn(u *limitseed.ClaudeUsage, w statsspend.Window) float64 {
	type response struct {
		best  limitseed.ClaudeTurn
		first time.Time
	}
	seen := map[string]*response{}
	for _, tr := range u.Transcripts {
		if tr.Late {
			continue
		}
		for _, turn := range tr.Turns {
			if turn.RequestID() == "" {
				continue
			}
			key := turn.RequestID() + "|" + turn.MessageID()
			if r := seen[key]; r == nil {
				seen[key] = &response{best: turn, first: turn.At}
			} else {
				if turn.Output > r.best.Output {
					r.best = turn
				}
				if turn.At.Before(r.first) {
					r.first = turn.At
				}
			}
		}
	}
	var sum float64
	for _, r := range seen {
		if !r.first.Before(w.Start) && r.first.Before(w.End) {
			sum += amountOf(r.best).Dollars
		}
	}
	return sum
}

func closeTo(got, want float64) bool { return math.Abs(got-want) < 1e-6 }

func TestSpendPageFill_BarTotalsCountEachResponseOnce(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	now := time.Now()
	s := r.spend(t)

	codex := window(t, s, wire.LimitIDCodexWeekly)
	if want := limitseed.CodexSeed(now).Expected().Dollars; !closeTo(codex.Total, want) {
		t.Errorf("codex weekly total = %v, want %v (forked replay, .jsonl.zst and sessions+archived copy count once)", codex.Total, want)
	}
	// A window total counts only its own harness's records.
	claude := window(t, s, wire.LimitIDClaudeWeekly)
	want := claudeDollarsIn(limitseed.SpendPageClaudeSeed(now), claude)
	if !closeTo(claude.Total, want) {
		t.Errorf("claude weekly total = %v, want %v", claude.Total, want)
	}
	var bars float64
	for _, b := range codex.Bars {
		bars += b.Dollars
	}
	if !closeTo(bars, codex.Total) {
		t.Errorf("codex bars add up to %v, total is %v", bars, codex.Total)
	}
}

func TestSpendPageFill_OldFileIsRemovedAndRestartAddsNothing(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	// The old ledger may be written again for coverage, but the record is moved.
	if old, err := os.ReadFile(filepath.Join(r.StateDir, tokenledger.ClaudeFileName)); err == nil && strings.Contains(string(old), limitseed.GoneRequestID) {
		t.Errorf("the old usage file still holds %s:\n%s", limitseed.GoneRequestID, old)
	}
	gone, ok, err := spendDB(t, r).Get("req_gone/msg_gone")
	if err != nil || !ok {
		t.Fatalf("gone record: ok=%v err=%v", ok, err)
	}
	if gone.Group != tokenledger.GroupChat {
		t.Errorf("gone record group = %q, want %q", gone.Group, tokenledger.GroupChat)
	}
	before, count := r.spend(t), recordCount(t, r)

	r.restartWeb(t)
	r.waitMigrated(t)
	after := r.spend(t)
	for _, id := range []string{wire.LimitIDClaudeWeekly, wire.LimitIDCodexWeekly} {
		if b, a := window(t, before, id).Total, window(t, after, id).Total; !closeTo(a, b) {
			t.Errorf("%s total %v before the restart, %v after", id, b, a)
		}
	}
	if n := recordCount(t, r); n != count {
		t.Errorf("records = %d after the restart, want %d", n, count)
	}
}

func TestSpendPageFill_DeletedTranscriptKeepsItsRecords(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	now := time.Now()
	before, count := r.spend(t), recordCount(t, r)
	var removed int
	for _, tr := range limitseed.ClaudeSeed(now).Transcripts {
		if tr.Session == "seed-review" {
			if err := os.Remove(tr.Path(r.Home())); err != nil {
				t.Fatal(err)
			}
			removed++
		}
	}
	if removed != 1 {
		t.Fatalf("removed %d review transcripts", removed)
	}
	r.restartWeb(t)
	r.waitMigrated(t)
	after := r.spend(t)
	if b, a := window(t, before, wire.LimitIDClaudeWeekly).Total, window(t, after, wire.LimitIDClaudeWeekly).Total; !closeTo(a, b) {
		t.Errorf("claude weekly total %v before the delete, %v after", b, a)
	}
	if n := recordCount(t, r); n != count {
		t.Errorf("records = %d after the delete, want %d", n, count)
	}
}

// The seam for "one file read" is the file's checkpoint: a poll that reads a
// file rewrites its checkpoint, and one that skips it leaves it as it was.
func seededCheckpoints(t *testing.T, r *running) (db *spendstore.Store, paths []string, checkpoints func() map[string]spendstore.FileProgress) {
	t.Helper()
	now := time.Now()
	db = spendDB(t, r)
	for _, tr := range limitseed.ClaudeSeed(now).Transcripts {
		if !tr.Late {
			paths = append(paths, tr.Path(r.Home()))
		}
	}
	for _, ro := range limitseed.CodexSeed(now).Rollouts {
		paths = append(paths, ro.Path(filepath.Join(r.Home(), ".codex")))
	}
	checkpoints = func() map[string]spendstore.FileProgress {
		out := map[string]spendstore.FileProgress{}
		for _, p := range paths {
			if fp, ok, err := db.Progress(p); err == nil && ok {
				out[p] = fp
			}
		}
		return out
	}
	return db, paths, checkpoints
}

func TestSpendPageFill_AppendingToOneTranscriptMovesOnlyItsCheckpoint(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	db, _, checkpoints := seededCheckpoints(t, r)
	before := checkpoints()
	var target string
	for _, tr := range limitseed.ClaudeSeed(time.Now()).Transcripts {
		if p := tr.Path(r.Home()); !tr.Late {
			if _, ok := before[p]; ok {
				target = p
				break
			}
		}
	}
	if target == "" {
		t.Fatal("no seeded transcript has a checkpoint")
	}
	f, err := os.OpenFile(target, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.WriteString("\n")
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the touched transcript's checkpoint to move", func() bool {
		fp, ok, _ := db.Progress(target)
		return ok && fp != before[target]
	})
	for p, was := range before {
		if p == target {
			continue
		}
		if got, ok, _ := db.Progress(p); !ok || got != was {
			t.Errorf("%s was read again: checkpoint %+v, was %+v", p, got, was)
		}
	}
}

func TestSpendPageFill_NewTranscriptIsReadAndOthersAreNot(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	now := time.Now()
	db, _, checkpoints := seededCheckpoints(t, r)
	before, count := checkpoints(), recordCount(t, r)
	if len(before) == 0 {
		t.Fatal("no file has a checkpoint")
	}

	var late limitseed.ClaudeTranscript
	for _, tr := range limitseed.ClaudeSeed(now).Transcripts {
		if tr.Session == "seed-dup" && tr.Child == "after-prune" {
			late = tr
		}
	}
	if err := late.Write(r.Home()); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "the new transcript", func() bool { return recordCount(t, r) == count+1 })
	if _, ok, _ := db.Progress(late.Path(r.Home())); !ok {
		t.Error("the new transcript has no checkpoint")
	}
	for p, was := range before {
		if got, ok, _ := db.Progress(p); !ok || got != was {
			t.Errorf("%s was read again: checkpoint %+v, was %+v", p, got, was)
		}
	}
}

func TestSpendPageFill_RecordWithNoTranscriptIsPartial(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	day := limitseed.GoneDay(time.Now())
	var found bool
	for _, c := range r.spend(t).Coverage {
		if c.Day == day {
			found = true
			if c.Claude != tokenledger.CoveragePartial {
				t.Errorf("claude coverage of %s = %q, want partial", day, c.Claude)
			}
		}
	}
	if !found {
		t.Errorf("no coverage for %s", day)
	}
}

func TestSpendPageFill_SecondRestartRunsNoFill(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	marker := filepath.Join(r.StateDir, "spend-import-done")
	first, err := os.Stat(marker)
	if err != nil {
		t.Fatalf("the step is not done after it ended: %v", err)
	}
	r.restartWeb(t)
	r.waitMigrated(t)
	r.restartWeb(t)
	r.waitMigrated(t)
	second, err := os.Stat(marker)
	if err != nil || !second.ModTime().Equal(first.ModTime()) {
		t.Errorf("marker after two restarts: %v, %v; was %v", second, err, first.ModTime())
	}
}
