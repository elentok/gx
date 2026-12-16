package limitseed

import (
	"testing"
	"time"
)

func TestGapDays_EveryWeekday(t *testing.T) {
	start := time.Date(2026, 12, 7, 15, 0, 0, 0, time.Local)
	for i := range 7 {
		now := start.AddDate(0, 0, i)
		t.Run(now.Weekday().String(), func(t *testing.T) {
			g := GapDays(now)
			days := map[string]int{"Unavailable": g.Unavailable, "Partial": g.Partial, "Gone": g.Gone}
			seen := map[int]string{}
			for name, ago := range days {
				if ago < 1 || ago > 6 {
					t.Errorf("%s = %d days back, want 1..6", name, ago)
				}
				if other, ok := seen[ago]; ok {
					t.Errorf("%s and %s are both %d days back, want distinct days", name, other, ago)
				}
				seen[ago] = name
			}
		})
	}
}
