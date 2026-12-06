package limitsflows

import (
	"math"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/spendlimit"
)

func near(got, want float64) bool { return math.Abs(got-want) < 0.01 }

// spendDays is the amount of each day of the stats, by date.
func spendDays(s wire.Stats) map[string]float64 {
	out := map[string]float64{}
	for _, d := range s.ClaudeSpend.Days {
		out[d.Date] = d.Amount
	}
	return out
}

func TestSpendLimitHistory_SummaryHasChipAndForecast(t *testing.T) {
	t.Parallel()
	sum := startReading(t, "spend-limit", "--shape", "history").summary(t)
	s := sum.SpendLimit
	if s == nil || s.Chip == nil || s.Forecast == nil {
		t.Fatalf("spend limit %+v, want a chip and a forecast", s)
	}
	if !near(s.Chip.Today, 12.67) || !near(s.Chip.Yesterday, 21) || s.Chip.Direction != spendlimit.ChipDirectionDown {
		t.Errorf("chip %+v, want 12.67 vs 21.00, down", s.Chip)
	}
	f := s.Forecast
	if f.Status != spendlimit.ForecastStatusProjected || f.RunsOutAt == 0 || f.RunsOutAt >= s.ResetsAt {
		t.Errorf("forecast %+v, want projected and out before the reset at %d", f, s.ResetsAt)
	}
}

func TestSpendLimitHistory_StatsCarryDaysSamplesAndForecast(t *testing.T) {
	t.Parallel()
	r := startReading(t, "spend-limit", "--shape", "history")
	for _, days := range []string{"14", "30"} {
		c := r.stats(t, "--range", days).ClaudeSpend
		if !c.HasSamples || c.Currency != "$" || len(c.Days) < 8 {
			t.Fatalf("range %s: spend %+v, want samples in $ and the days", days, c)
		}
		if c.Limit == nil || c.Limit.Limit != 250 || c.Forecast == nil || len(c.Samples) == 0 {
			t.Errorf("range %s: limit %+v forecast %+v samples %d, want all three", days, c.Limit, c.Forecast, len(c.Samples))
		}
		if c.WeekAverage == nil || !near(*c.WeekAverage, 10.09) {
			t.Errorf("range %s: week average %v, want 10.09", days, c.WeekAverage)
		}
		if got := spendDays(r.stats(t, "--range", days)); !near(got[time.Now().AddDate(0, 0, -1).Format(time.DateOnly)], 21) {
			t.Errorf("range %s: yesterday %v, want 21", days, got)
		}
	}
}

func TestSpendLimitHistory_SameDaysAfterARestart(t *testing.T) {
	t.Parallel()
	r := startReading(t, "spend-limit", "--shape", "history")
	// The web sign-in does not survive a restart, so restart before the first read.
	r.serverCtl(t, "kill")
	r.serverCtl(t, "start")
	waitUntil(t, "the server", r.up)
	got := spendDays(r.stats(t, "--range", "30"))
	if !near(got[time.Now().AddDate(0, 0, -1).Format(time.DateOnly)], 21) || !near(got[time.Now().AddDate(0, 0, -7).Format(time.DateOnly)], 8) {
		t.Errorf("days after the restart %v, want the seeded amounts", got)
	}
}

func TestSpendLimitHistory_NoPeriodHasDaysAndNoForecast(t *testing.T) {
	t.Parallel()
	r := startReading(t, "spend-limit", "--shape", "no-period")
	if s := r.summary(t).SpendLimit; s == nil || s.Forecast == nil || s.Forecast.Status != spendlimit.ForecastStatusNone {
		t.Errorf("summary spend limit %+v, want a none forecast", s)
	}
	c := r.stats(t, "--range", "30").ClaudeSpend
	if !c.HasSamples || c.Forecast == nil || c.Forecast.Status != spendlimit.ForecastStatusNone || !near(spendDays(r.stats(t, "--range", "30"))[time.Now().AddDate(0, 0, -1).Format(time.DateOnly)], 21) {
		t.Errorf("spend %+v, want days and a none forecast", c)
	}
}

func TestSpendLimitHistory_NoLimitHasNoSpendData(t *testing.T) {
	t.Parallel()
	c := startReading(t, "spend-limit", "--shape", "no-limit").stats(t, "--range", "30").ClaudeSpend
	if c.HasSamples || c.Limit != nil || c.Forecast != nil || len(c.Samples) != 0 {
		t.Errorf("spend %+v, want no spend data", c)
	}
}
