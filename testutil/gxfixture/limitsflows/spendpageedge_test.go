package limitsflows

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
)

func wantNotOpen(t *testing.T, s statsspend.Spend, id string) {
	t.Helper()
	w := window(t, s, id)
	if w.Open || len(w.Bars) != 0 || w.Total != 0 {
		t.Errorf("%s: open=%v bars=%d total=%v, want a window that is not open with no bars and no total", id, w.Open, len(w.Bars), w.Total)
	}
}

// addReading replaces the limit history with its seed readings plus one more,
// and restarts so the server reads it.
func (r *running) addReading(t *testing.T, id string, extra wire.LimitSample) {
	t.Helper()
	samples := limitseed.Shapes["not-open"](time.Now()).Samples
	samples[id] = append(samples[id], extra)
	if err := limits.SeedHistory(r.StateDir, samples); err != nil {
		t.Fatal(err)
	}
	r.restartWeb(t)
}

func TestSpendPageEdge_NotOpenWindowsAndTheNewReading(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "not-open")
	defer r.Stop(t)
	r.waitMigrated(t)
	ids := []string{wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, wire.LimitIDCodex5h, wire.LimitIDCodexWeekly}
	s := r.spend(t)
	for _, id := range ids {
		wantNotOpen(t, s, id)
	}

	// Codex has not started its weekly window: a 0% reading whose reset time is a week after it.
	now := time.Now()
	r.addReading(t, wire.LimitIDCodexWeekly, wire.LimitSample{
		LimitID: wire.LimitIDCodexWeekly, UsedPercentage: 0,
		ReceivedAt: now.Unix(), ResetsAt: now.Add(7 * 24 * time.Hour).Unix(),
	})
	wantNotOpen(t, r.spend(t), wire.LimitIDCodexWeekly)

	// A later reading starts the window; it holds the Codex spend since the reset.
	r.addReading(t, wire.LimitIDCodexWeekly, wire.LimitSample{
		LimitID: wire.LimitIDCodexWeekly, UsedPercentage: 3,
		ReceivedAt: now.Unix(), ResetsAt: now.Add(4 * 24 * time.Hour).Unix(),
	})
	want := limitseed.CodexSeed(now).Expected().Dollars
	waitUntil(t, "the Codex weekly window to open with its spend", func() bool {
		w := window(t, r.spend(t), wire.LimitIDCodexWeekly)
		return w.Open && closeTo(w.Total, want)
	})
}

func TestSpendPageEdge_GapsDayStates(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "gaps")
	defer r.Stop(t)
	r.waitMigrated(t)
	now := time.Now()
	g := limitseed.GapDays(now)
	day := func(ago int) string { return limitseed.LocalMidnight(now).AddDate(0, 0, -ago).Format(time.DateOnly) }
	want := map[string]statsspend.DayCoverage{}
	for ago, claude := range map[int]string{
		g.Unavailable: spendstore.CoverageUnavailable,
		g.Partial:     spendstore.CoveragePartial,
		g.Gone:        spendstore.CoveragePartial,
	} {
		want[day(ago)] = statsspend.DayCoverage{Claude: claude}
	}

	// The Codex fill is whole once its unreadable rollout has marked its days.
	var cov map[string]statsspend.DayCoverage
	waitUntil(t, "the Codex coverage", func() bool {
		cov = map[string]statsspend.DayCoverage{}
		for _, c := range r.spend(t).Coverage {
			cov[c.Day] = c
		}
		return cov[day(g.CodexPartial)].Codex == spendstore.CoveragePartial
	})
	for d, w := range want {
		if got := cov[d].Claude; got != w.Claude {
			t.Errorf("claude on %s = %q, want %q", d, got, w.Claude)
		}
	}
	for ago := g.CodexPartial; ago >= 0; ago-- {
		if got := cov[day(ago)].Codex; got != spendstore.CoveragePartial {
			t.Errorf("codex %d days ago = %q, want partial (an unreadable rollout)", ago, got)
		}
	}
	// A real $0 day: observed, and the older rollout spent on the day before it only.
	if got := cov[day(g.CodexZero)].Codex; got != spendstore.CoverageObserved {
		t.Errorf("codex %d days ago = %q, want observed with $0", g.CodexZero, got)
	}

	s := r.spend(t)
	if w := window(t, s, wire.LimitIDClaudeWeekly); w.Total <= 0 {
		t.Errorf("claude weekly total = %v, want the spend of the partial and observed days kept", w.Total)
	}
	nodata := window(t, s, wire.LimitIDCodex5h)
	if !nodata.Open || nodata.Total != 0 {
		t.Errorf("codex 5h open=%v total=%v, want an open window with no spend at all", nodata.Open, nodata.Total)
	}
	for _, b := range nodata.Bars {
		if b.Dollars != 0 {
			t.Errorf("codex 5h bar at %v = %v, want 0", b.At, b.Dollars)
		}
	}
}
