package limitseed

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
)

// dayGain is how much a limit rose within one local day (daysAgo 0 is today):
// the last sample of the day minus the last one before it.
func dayGain(samples []wire.LimitSample, now time.Time, daysAgo int) float64 {
	m := LocalMidnight(now).AddDate(0, 0, -daysAgo)
	var before, last float64
	for _, s := range samples {
		at := time.Unix(s.ReceivedAt, 0)
		switch {
		case at.Before(m):
			before = s.UsedPercentage
		case at.Before(m.AddDate(0, 0, 1)):
			last = s.UsedPercentage
		}
	}
	return last - before
}

func daysCovered(samples []wire.LimitSample, now time.Time) int {
	if len(samples) == 0 {
		return 0
	}
	first := LocalMidnight(time.Unix(samples[0].ReceivedAt, 0))
	return int(LocalMidnight(now).Sub(first).Round(24*time.Hour)/(24*time.Hour)) + 1
}

func latest(samples []wire.LimitSample) wire.LimitSample { return samples[len(samples)-1] }

func TestShapes_SeedTheHistory(t *testing.T) {
	now := time.Now()
	checkMenu := func(t *testing.T, s Seed) {
		if s.Report.FiveHour == nil || s.Report.SevenDay == nil || s.Report.SevenDay.UsedPercentage != 81 {
			t.Fatalf("want Claude 5h and weekly at 81%%: %+v", s.Report)
		}
		claude := s.Samples[wire.LimitIDClaudeWeekly]
		if got := daysCovered(claude, now); got < 7 {
			t.Errorf("Claude weekly history covers %d days, want 7", got)
		}
		if today, yesterday := dayGain(claude, now, 0), dayGain(claude, now, 1); today != 7 || yesterday != 5 {
			t.Errorf("Claude weekly gained %v today and %v yesterday, want 7 and 5", today, yesterday)
		}
		if codex := latest(s.Samples[wire.LimitIDCodexWeekly]); codex.UsedPercentage != 40 || codex.ResetsAt <= now.Unix() {
			t.Errorf("Codex weekly latest = %+v, want 40%% with the reset ahead", codex)
		}
		for _, id := range []string{wire.LimitIDClaude5h, wire.LimitIDCodex5h} {
			if len(s.Samples[id]) == 0 {
				t.Errorf("no history for %s", id)
			}
		}
	}

	t.Run("default is menu", func(t *testing.T) {
		// The fixture's default shape name is "menu" (gxfixture limits.go).
		checkMenu(t, Shapes["menu"](now))
	})
	t.Run("menu", func(t *testing.T) { checkMenu(t, Shapes["menu"](now)) })
	t.Run("few-days", func(t *testing.T) {
		s := Shapes["few-days"](now)
		if s.Report.SevenDay == nil || s.Report.SevenDay.UsedPercentage != 22 {
			t.Fatalf("want Claude weekly at 22%%: %+v", s.Report)
		}
		claude := s.Samples[wire.LimitIDClaudeWeekly]
		if first := time.Unix(claude[0].ReceivedAt, 0); first.Before(LocalMidnight(now)) || !first.Before(now) {
			t.Errorf("first sample at %v, want earlier today", first)
		}
		if len(s.Samples[wire.LimitIDCodexWeekly]) > 0 {
			t.Errorf("Codex data seeded: %+v", s.Samples)
		}
	})
	t.Run("stale", func(t *testing.T) {
		s := Shapes["stale"](now)
		for _, id := range []string{wire.LimitIDClaudeWeekly, wire.LimitIDCodexWeekly} {
			samples := s.Samples[id]
			if got := daysCovered(samples, now); got < 7 {
				t.Errorf("%s history covers %d days, want 7", id, got)
			}
			l := latest(samples)
			if age := now.Sub(time.Unix(l.ReceivedAt, 0)); age < 10*time.Minute {
				t.Errorf("%s newest reading %v old, want over 10m", id, age)
			}
			if l.ResetsAt <= now.Unix() {
				t.Errorf("%s reset is not in the future", id)
			}
		}
	})
	t.Run("past-reset", func(t *testing.T) {
		s := Shapes["past-reset"](now)
		if s.Report.SevenDay == nil || s.Report.SevenDay.ResetsAt >= now.Unix() {
			t.Fatalf("weekly reset is not in the past: %+v", s.Report.SevenDay)
		}
		claude := s.Samples[wire.LimitIDClaudeWeekly]
		if first := time.Unix(claude[0].ReceivedAt, 0); now.Sub(first) < 71*time.Hour {
			t.Errorf("first sample at %v, want history from three days ago", first)
		}
	})
}

func TestObservedThrough(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Skipf("no tzdata: %v", err)
	}
	cases := map[string]struct{ now, from, start, end time.Time }{
		"just after midnight": {
			now:   time.Date(2026, 6, 10, 0, 0, 30, 0, time.Local),
			from:  time.Date(2026, 6, 3, 15, 0, 0, 0, time.Local),
			start: time.Date(2026, 6, 3, 0, 0, 0, 0, time.Local),
			end:   time.Date(2026, 6, 11, 0, 0, 0, 0, time.Local),
		},
		"noon": {
			now:   time.Date(2026, 6, 10, 12, 0, 0, 0, time.Local),
			from:  time.Date(2026, 6, 3, 0, 0, 0, 0, time.Local),
			start: time.Date(2026, 6, 3, 0, 0, 0, 0, time.Local),
			end:   time.Date(2026, 6, 11, 0, 0, 0, 0, time.Local),
		},
		"23:59": {
			now:   time.Date(2026, 6, 10, 23, 59, 0, 0, time.Local),
			from:  time.Date(2026, 6, 9, 12, 0, 0, 0, time.Local),
			start: time.Date(2026, 6, 9, 0, 0, 0, 0, time.Local),
			end:   time.Date(2026, 6, 11, 0, 0, 0, 0, time.Local),
		},
		"DST change day": {
			now:   time.Date(2026, 3, 29, 12, 0, 0, 0, berlin),
			from:  time.Date(2026, 3, 28, 18, 0, 0, 0, berlin),
			start: time.Date(2026, 3, 28, 0, 0, 0, 0, berlin),
			end:   time.Date(2026, 3, 30, 0, 0, 0, 0, berlin),
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := ObservedThrough(c.now, c.from)
			if !got.Start.Equal(c.start) || !got.End.Equal(c.end) {
				t.Errorf("ObservedThrough = %v..%v, want %v..%v", got.Start, got.End, c.start, c.end)
			}
		})
	}
}
