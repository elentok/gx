package limits

import (
	"time"

	"github.com/elentok/gx/server/wire/statspage"
)

// StatsDayLayout is the day label format of the stats ranges.
const StatsDayLayout = DayLayout

// StatsWindow maps instants onto the range's local days, ending today.
type StatsWindow struct {
	// Range is the asked range. It does not size anything: use len(Days).
	Range int
	Days  []time.Time // local midnight of each day, oldest first
	// Coming is the days of this week after today, on the two-week range only.
	Coming []time.Time
	index  map[string]int
}

// NewStatsWindow is the window of the asked range, ending today. The two-week
// range is calendar weeks: it starts on last week's Sunday.
func NewStatsWindow(asked int, now time.Time) StatsWindow {
	w := StatsWindow{Range: asked, index: map[string]int{}}
	// time.Date per day, not Add, keeps one entry per day across a DST change.
	dayFromToday := func(i int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()+i, 0, 0, 0, 0, time.Local)
	}
	back := asked - 1
	if asked == statspage.StatsRangeTwoWeeks {
		back = int(now.Weekday()) + 7
		for i := 1; i <= int(time.Saturday-now.Weekday()); i++ {
			w.Coming = append(w.Coming, dayFromToday(i))
		}
	}
	for i := back; i >= 0; i-- {
		day := dayFromToday(-i)
		w.index[day.Format(StatsDayLayout)] = len(w.Days)
		w.Days = append(w.Days, day)
	}
	return w
}

// PrevOffset is how many days before the window its previous window starts.
// The two-week range shifts by two weeks, so weekdays compare with the same
// weekdays however far into the week today is.
func (w StatsWindow) PrevOffset() int {
	if w.Range == statspage.StatsRangeTwoWeeks {
		return 14
	}
	return len(w.Days)
}

// Labels is each day as StatsDayLayout.
func (w StatsWindow) Labels() []string { return dayLabels(w.Days) }

// ComingLabels is each coming day as StatsDayLayout, nil when there is none.
func (w StatsWindow) ComingLabels() []string { return dayLabels(w.Coming) }

func dayLabels(days []time.Time) []string {
	var out []string
	for _, d := range days {
		out = append(out, d.Format(StatsDayLayout))
	}
	return out
}

// Bucket is the day index of t in the server's local time zone, or -1 when t is
// unset or outside the range.
func (w StatsWindow) Bucket(t time.Time) int {
	if t.IsZero() {
		return -1
	}
	i, ok := w.index[t.In(time.Local).Format(StatsDayLayout)]
	if !ok {
		return -1
	}
	return i
}
