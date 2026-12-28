package stats

import (
	"fmt"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/webperf"
)

type lcpBatch struct {
	day   string
	count int
	value float64
}

// lcpChange is the LCP card's change on the two-week range as of now.
func lcpChange(t *testing.T, now time.Time, batches ...lcpBatch) *float64 {
	t.Helper()
	store, err := webperf.Open(t.TempDir(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, b := range batches {
		day, err := time.ParseInLocation(webperf.DayLayout, b.day, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		samples := make([]webperf.Sample, b.count)
		for i := range samples {
			n++
			samples[i] = webperf.Sample{ID: fmt.Sprint(n), Session: "s", Metric: "lcp", Tab: "hard", Env: "prod", Value: b.value, Timestamp: day.UnixMilli()}
		}
		if _, dropped, err := store.Append(day.Add(12*time.Hour), samples); err != nil || dropped > 0 {
			t.Fatalf("append %s: dropped %d, %v", b.day, dropped, err)
		}
	}
	store.Close()

	out, err := buildWebPerformance(store, limits.NewStatsWindow(statspage.StatsRangeTwoWeeks, now), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range out.HardLoads {
		if c.Metric == "lcp" {
			return c.ChangePct
		}
	}
	t.Fatalf("no lcp card in %+v", out.HardLoads)
	return nil
}

func TestBuildWebPerformance_TwoWeeksComparesTheSameDaysTwoWeeksEarlier(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		today string
		last  string // last day of the previous window
		after string // first day past it, "" when that day is in the current window
	}{
		{"Sunday", "2026-11-29", "2026-11-15", "2026-11-16"},
		{"Tuesday", "2026-12-01", "2026-11-17", "2026-11-18"},
		{"Saturday", "2026-12-05", "2026-11-21", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			today, err := time.ParseInLocation(webperf.DayLayout, tt.today, time.Local)
			if err != nil {
				t.Fatal(err)
			}
			batches := []lcpBatch{
				{"2026-11-08", 20, 1000},
				{tt.last, 20, 1000},
				{tt.today, 20, 2000},
			}
			if tt.after != "" {
				batches = append(batches, lcpBatch{tt.after, 100, 5000})
			}

			got := lcpChange(t, today.Add(12*time.Hour), batches...)

			if got == nil || *got != 100 {
				t.Errorf("change = %v, want 100", fmtPct(got))
			}
		})
	}
}

func TestBuildWebPerformance_TwoWeeksChangeIsNullWithoutTheFirstPreviousDay(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.Local)

	// The previous window starts on 11-08, one day before the oldest stored day.
	got := lcpChange(t, now,
		lcpBatch{"2026-11-09", 20, 1000},
		lcpBatch{"2026-11-17", 20, 1000},
		lcpBatch{"2026-12-01", 20, 2000})

	if got != nil {
		t.Errorf("change = %v, want none", fmtPct(got))
	}
}

func fmtPct(p *float64) string {
	if p == nil {
		return "none"
	}
	return fmt.Sprintf("%g%%", *p)
}
