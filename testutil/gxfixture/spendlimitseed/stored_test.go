package spendlimitseed

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	wire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tokenledger"
)

func TestSeedStored_WritesSamplesTranscriptsAndLimit(t *testing.T) {
	now := time.Date(2026, time.June, 10, 10, 30, 0, 0, time.Local)
	from := now.AddDate(0, 0, -7)
	reset := now.AddDate(0, 0, 3).Truncate(time.Hour)
	turn := limitseed.ClaudeTurn{At: now.Add(-time.Hour), ID: "gw01", Model: "claude-sonnet-4-5", Input: 10, Output: 20}
	st := Stored{
		Samples: []spendlimit.Sample{{Used: 5, Limit: 50, Symbol: "$", Period: wire.SpendPeriodWeekly, ResetsAt: reset.Unix(), ReceivedAt: from.Unix()}},
		Records: limitseed.Seed{Claude: &limitseed.ClaudeUsage{
			Transcripts: []limitseed.ClaudeTranscript{{Session: "gw-session", Cwd: "/work/gw", Turns: []limitseed.ClaudeTurn{turn}}},
			Observed:    []tokenledger.Interval{limitseed.ObservedThrough(now, from)},
		}},
		Limit: &spendlimit.Limit{Used: 20, Limit: 50, Symbol: "$", Percent: 40, Period: wire.SpendPeriodWeekly, ResetsAt: reset},
	}
	stateDir, root := t.TempDir(), t.TempDir()
	if err := SeedStored(stateDir, root, st, now); err != nil {
		t.Fatal(err)
	}

	if got := spendlimit.OpenHistory(stateDir).Samples(); len(got) != 1 || got[0].Used != 5 {
		t.Fatalf("history samples = %+v, want the one seeded sample", got)
	}
	got := spendlimit.OpenStore(stateDir).Block(now, 0)
	if got == nil || got.Used != 20 || got.Limit != 50 || got.Symbol != "$" || got.Period != wire.SpendPeriodWeekly || got.ResetsAt != reset.Unix() || got.ReceivedAt != now.Unix() {
		t.Fatalf("stored limit = %+v, want 20 of 50 $ weekly resetting %d received %d", got, reset.Unix(), now.Unix())
	}

	home := filepath.Join(root, "home")
	tr := st.Records.Claude.Transcripts[0]
	if _, err := os.Stat(tr.Path(home)); err != nil {
		t.Fatalf("transcript missing: %v", err)
	}
	for _, tn := range tr.Turns {
		if tn.RequestID() == "" || tn.At.IsZero() {
			t.Errorf("turn %s lacks a request ID or a time", tn.ID)
		}
	}

	ledger := tokenledger.OpenClaude(stateDir)
	first, last, err := ledger.CoverageSpan(home, time.Local)
	if err != nil {
		t.Fatal(err)
	}
	if first != from.Format(time.DateOnly) || last != now.Format(time.DateOnly) {
		t.Fatalf("coverage = %s..%s, want %s..%s", first, last, from.Format(time.DateOnly), now.Format(time.DateOnly))
	}
	if len(st.Records.Claude.Gaps) != 0 {
		t.Fatalf("gaps = %v, want none", st.Records.Claude.Gaps)
	}
}

func TestSeedStored_NilLimitStoresNone(t *testing.T) {
	stateDir := t.TempDir()
	if err := SeedStored(stateDir, t.TempDir(), Stored{}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := spendlimit.OpenStore(stateDir).Block(time.Now(), 0); got != nil {
		t.Fatalf("stored limit = %+v, want none", got)
	}
}
