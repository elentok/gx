package timeutil

import (
	"testing"
	"time"
)

func TestLaterAndEarlier(t *testing.T) {
	t.Parallel()
	early := time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)
	late := early.Add(time.Hour)
	// The same instant as early, told apart by its location.
	earlyElsewhere := early.In(time.FixedZone("east", 3600))
	var zero time.Time
	for name, tc := range map[string]struct {
		a, b           time.Time
		later, earlier time.Time
	}{
		"early then late":       {a: early, b: late, later: late, earlier: early},
		"late then early":       {a: late, b: early, later: late, earlier: early},
		"equal keeps the first": {a: early, b: earlyElsewhere, later: early, earlier: early},
		"equal, swapped":        {a: earlyElsewhere, b: early, later: earlyElsewhere, earlier: earlyElsewhere},
		"zero first":            {a: zero, b: early, later: early, earlier: zero},
		"zero second":           {a: early, b: zero, later: early, earlier: zero},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := Later(tc.a, tc.b); got != tc.later {
				t.Errorf("Later(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.later)
			}
			if got := Earlier(tc.a, tc.b); got != tc.earlier {
				t.Errorf("Earlier(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.earlier)
			}
		})
	}
}
