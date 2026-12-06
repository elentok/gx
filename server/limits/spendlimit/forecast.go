package spendlimit

import (
	"math"
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// forecastMinDays is the full local days of history a forecast needs, and
// paceDays caps the days the pace averages over. They match the weekly model.
const (
	forecastMinDays = 3
	paceDays        = 7
)

func dayStart(now time.Time, daysAgo int) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day()-daysAgo, 0, 0, 0, 0, time.Local)
}

// fullDay reports whether the local day daysAgo starts on or after the first
// sample (firstAt, epoch seconds), so all of it could have been seen.
func fullDay(firstAt int64, now time.Time, daysAgo int) bool {
	return firstAt != 0 && !dayStart(now, daysAgo).Before(time.Unix(firstAt, 0))
}

func dayAmount(days map[string]float64, now time.Time, daysAgo int) float64 {
	return days[dayStart(now, daysAgo).Format(dayLayout)]
}

func roundCents(amount float64) float64 { return float64(cents(amount)) / 100 }

// Chip compares today's amount so far with yesterday's, in money rounded to
// cents. It is nil until yesterday is a full local day; a quiet day counts as 0.
func Chip(days map[string]float64, firstAt int64, now time.Time) *wire.SpendChip {
	if !fullDay(firstAt, now, 1) {
		return nil
	}
	today, yesterday := roundCents(dayAmount(days, now, 0)), roundCents(dayAmount(days, now, 1))
	dir := wire.ChipDirectionEqual
	switch {
	case today > yesterday:
		dir = wire.ChipDirectionUp
	case today < yesterday:
		dir = wire.ChipDirectionDown
	}
	return &wire.SpendChip{Today: today, Yesterday: yesterday, Direction: dir}
}

// Pace is the average daily amount over the last full local days, up to
// paceDays, today left out. ok is false below forecastMinDays full days.
func Pace(days map[string]float64, firstAt int64, now time.Time) (pace float64, ok bool) {
	n := 0
	for n < paceDays && fullDay(firstAt, now, n+1) {
		n++
	}
	if n < forecastMinDays {
		return 0, false
	}
	total := 0.0
	for i := 1; i <= n; i++ {
		total += dayAmount(days, now, i)
	}
	return total / float64(n), true
}

// Forecast projects the amount at reset for the limit l as of now. The none
// cases come first, so a reached limit with little data shows nothing.
func Forecast(days map[string]float64, firstAt int64, l wire.SpendLimit, now time.Time) wire.SpendForecast {
	if l.Period == wire.SpendPeriodDaily || l.ResetsAt == 0 || l.Waiting || l.Reached ||
		now.Unix() >= l.ResetsAt || l.Used >= l.Limit {
		return wire.SpendForecast{Status: wire.ForecastStatusNone}
	}
	pace, ok := Pace(days, firstAt, now)
	if !ok {
		return wire.SpendForecast{Status: wire.ForecastStatusNeedsData}
	}
	out := wire.SpendForecast{Status: wire.ForecastStatusProjected, Pace: pace, AtReset: l.Percent}
	if pace == 0 {
		return out
	}
	daysLeft := float64(l.ResetsAt-now.Unix()) / 86400
	atReset := l.Used + pace*daysLeft
	out.AtReset = int(math.Round(atReset / l.Limit * 100))
	if atReset > l.Limit {
		out.RunsOutAt = now.Unix() + int64((l.Limit-l.Used)/pace*86400)
	}
	return out
}
