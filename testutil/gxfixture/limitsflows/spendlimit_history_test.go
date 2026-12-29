package limitsflows

import (
	"math"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statspage"
)

func near(got, want float64) bool { return math.Abs(got-want) < 0.01 }

// spendDays is the amount of each day of the stats, by date.
func spendDays(s statspage.Stats) map[string]float64 {
	out := map[string]float64{}
	for _, d := range s.ClaudeSpend.Days {
		out[d.Date] = d.Amount
	}
	return out
}

// Large: a limit with no period could lose its day bars or invent a forecast between the seed, store and served API.
func TestSpendLimitHistory_NoPeriodHasDaysAndNoForecast(t *testing.T) {
	t.Parallel()
	r := startReading(t, "spend-limit", "--shape", "no-period")
	if s := r.summary(t).SpendLimit; s == nil || s.Forecast == nil || s.Forecast.Status != spendlimit.ForecastStatusNone {
		t.Errorf("summary spend limit %+v, want a none forecast", s)
	}
	c := r.Stats(t, 30, "").ClaudeSpend
	if !c.HasSamples || c.Forecast == nil || c.Forecast.Status != spendlimit.ForecastStatusNone || !near(spendDays(r.Stats(t, 30, ""))[time.Now().AddDate(0, 0, -1).Format(time.DateOnly)], 21) {
		t.Errorf("spend %+v, want days and a none forecast", c)
	}
}
