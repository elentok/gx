package limitsflows

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/tokenledger"
)

// seedDayIndex is where the seed day sits in a served day list. Days after it
// are the caller's to ignore.
func seedDayIndex(days []string, seeded time.Time) (int, bool) {
	i := slices.Index(days, seeded.In(time.Local).Format(tokenledger.DayLayout))
	return i, i >= 0
}

// servedSeedDay is seedDayIndex for the shared fixture, failing the test when
// the response no longer holds the day. The day comes from the fixture's seed
// time, never a later clock: local midnight can pass between seed and read.
func servedSeedDay(t *testing.T, days []string) int {
	t.Helper()
	seeded := sharedStatsPage(t).SeededAt()
	i, ok := seedDayIndex(days, seeded)
	if !ok {
		t.Fatalf("the seed day %s is not in the served days %v", seeded.In(time.Local).Format(tokenledger.DayLayout), days)
	}
	return i
}

func TestSeedDayIndex(t *testing.T) {
	t.Parallel()
	seeded := time.Date(2026, 3, 10, 23, 59, 0, 0, time.Local)
	for name, c := range map[string]struct {
		days  []string
		want  int
		found bool
	}{
		"ends on the seed day":        {[]string{"2026-03-09", "2026-03-10"}, 1, true},
		"ends one day after midnight": {[]string{"2026-03-09", "2026-03-10", "2026-03-11"}, 1, true},
		"seed day is absent":          {[]string{"2026-03-11", "2026-03-12"}, -1, false},
	} {
		got, ok := seedDayIndex(c.days, seeded)
		if got != c.want || ok != c.found || ok != slices.Contains(c.days, "2026-03-10") {
			t.Errorf("%s: seedDayIndex = %d, %v, want %d, %v", name, got, ok, c.want, c.found)
		}
	}
}
