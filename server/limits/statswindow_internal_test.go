package limits

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/limitburn"
	"github.com/elentok/gx/server/wire/statspage"
)

// novDays is the day labels from..to of November 2026.
func novDays(from, to int) []string {
	var out []string
	for d := from; d <= to; d++ {
		out = append(out, fmt.Sprintf("2026-11-%02d", d))
	}
	return out
}

func TestNewStatsWindow_TwoWeeksStartsOnLastWeeksSunday(t *testing.T) {
	withLocalZone(t, time.FixedZone("test", 2*3600))
	sunday := novDays(22, 29)
	tuesday := append(novDays(22, 30), "2026-12-01")
	saturday := append(novDays(22, 30), "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05")
	for _, tc := range []struct {
		name         string
		month, day   int
		days, coming []string
	}{
		{"sunday", 11, 29, sunday, []string{
			"2026-11-30", "2026-12-01", "2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05",
		}},
		{"tuesday", 12, 1, tuesday, []string{"2026-12-02", "2026-12-03", "2026-12-04", "2026-12-05"}},
		{"saturday", 12, 5, saturday, nil},
	} {
		now := time.Date(2026, time.Month(tc.month), tc.day, 12, 0, 0, 0, time.Local)
		w := NewStatsWindow(statspage.StatsRangeTwoWeeks, now)
		if got := w.Labels(); !slices.Equal(got, tc.days) {
			t.Errorf("%s: days = %v, want %v", tc.name, got, tc.days)
		}
		if got := w.ComingLabels(); !slices.Equal(got, tc.coming) {
			t.Errorf("%s: coming = %v, want %v", tc.name, got, tc.coming)
		}
		for _, n := range []int{statspage.StatsRangeMonth, statspage.StatsRangeQuarter} {
			w := NewStatsWindow(n, now)
			if len(w.Days) != n || w.Labels()[n-1] != now.Format(StatsDayLayout) || w.ComingLabels() != nil {
				t.Errorf("%s range %d: %d days ending %s, coming %v", tc.name, n, len(w.Days), w.Labels()[len(w.Days)-1], w.ComingLabels())
			}
		}
	}
}

func TestBuildLimitBurn_ForecastIgnoresTheRange(t *testing.T) {
	withLocalZone(t, time.FixedZone("test", 2*3600))
	r := time.Date(2026, 12, 7, 0, 0, 0, 0, time.Local)
	samples := []wire.LimitSample{
		ls(10, r, 2026, 11, 28, 8, 0), ls(20, r, 2026, 11, 28, 9, 0), ls(35, r, 2026, 11, 29, 9, 0),
	}
	for _, day := range []int{29, 31, 35} { // Sunday, Tuesday, Saturday
		now := time.Date(2026, 11, day, 12, 0, 0, 0, time.Local)
		var first *limitburn.LimitForecast
		for _, n := range []int{statspage.StatsRangeTwoWeeks, statspage.StatsRangeMonth, statspage.StatsRangeQuarter} {
			win := NewStatsWindow(n, now)
			got := buildLimitBurn(samples, &samples[len(samples)-1], win, now)
			if len(got.Days) != len(win.Days) {
				t.Errorf("%s range %d: %d points, want %d", now.Weekday(), n, len(got.Days), len(win.Days))
			}
			if first == nil {
				first = got.Forecast
			} else if !reflect.DeepEqual(got.Forecast, first) {
				t.Errorf("%s range %d: forecast = %+v, want %+v", now.Weekday(), n, got.Forecast, first)
			}
		}
	}
}
