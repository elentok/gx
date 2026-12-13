package limitsflows

import (
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
)

func TestSpendPageRange_HoldsTheSeededDays(t *testing.T) {
	r := startWith(t, "spend-page", nil, "--shape", "range")
	defer r.Stop(t)
	r.waitMigrated(t)
	now := time.Now()
	g := limitseed.GapDays(now)
	day := func(ago int) string { return limitseed.LocalMidnight(now).AddDate(0, 0, -ago).Format(time.DateOnly) }

	s := r.spend(t, "--from", day(30), "--to", day(0))
	if s.Error != "" || len(s.Windows) != 2 {
		t.Fatalf("error %q with %d windows, want two range windows", s.Error, len(s.Windows))
	}
	claude, codex := s.Windows[0], s.Windows[1]
	if claude.BarMinutes != 1440 || !claude.Now || !claude.AtLeast {
		t.Errorf("claude bar_minutes=%d now=%v at_least=%v, want daily bars, a Now marker and a lower bound", claude.BarMinutes, claude.Now, claude.AtLeast)
	}
	if claude.Total <= 0 {
		t.Errorf("claude total = %v, want the spend of the observed, partial and no-time days", claude.Total)
	}
	cov := map[string]string{}
	for _, c := range s.Coverage {
		cov[c.Day] = c.Claude
	}
	for ago, want := range map[int]string{
		g.Unavailable: spendstore.CoverageUnavailable,
		g.Partial:     spendstore.CoveragePartial,
		g.Gone:        spendstore.CoveragePartial,
	} {
		if cov[day(ago)] != want {
			t.Errorf("claude on %s = %q, want %q", day(ago), cov[day(ago)], want)
		}
	}
	// The range starts before any Codex spend, and before its first coverage day.
	if codex.Total <= 0 || !codex.AtLeast {
		t.Errorf("codex total=%v at_least=%v, want its spend as a lower bound", codex.Total, codex.AtLeast)
	}

	before := r.spend(t, "--from", day(40), "--to", day(20))
	if got := before.Windows[1].Empty; got != "No Codex spend in this range" {
		t.Errorf("codex empty = %q, want the no-spend text for a range before its first day", got)
	}
	if after := r.spend(t, "--from", day(1), "--to", day(-1)); after.Error == "" {
		t.Errorf("a To after today read without an error")
	}
}
