package spendlimit

import (
	"testing"
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

var fcNow = time.Date(2026, 6, 15, 12, 0, 0, 0, time.Local)

// fcDay is the day key daysAgo before fcNow.
func fcDay(daysAgo int) string { return dayStart(fcNow, daysAgo).Format(dayLayout) }

// fcFirst is the first sample's time: 01:00, daysAgo days before fcNow.
func fcFirst(daysAgo int) int64 {
	return dayStart(fcNow, daysAgo).Add(time.Hour).Unix()
}

func TestChip(t *testing.T) {
	tests := []struct {
		name  string
		days  map[string]float64
		first int64
		want  *wire.SpendChip
	}{
		{"no samples", nil, 0, nil},
		{"yesterday not full", nil, fcFirst(1), nil},
		{"yesterday full, quiet", map[string]float64{fcDay(0): 2.5}, fcFirst(2),
			&wire.SpendChip{Today: 2.5, Yesterday: 0, Direction: wire.ChipDirectionUp}},
		{"down", map[string]float64{fcDay(0): 8.333, fcDay(1): 21}, fcFirst(2),
			&wire.SpendChip{Today: 8.33, Yesterday: 21, Direction: wire.ChipDirectionDown}},
		{"equal after rounding", map[string]float64{fcDay(0): 5.004, fcDay(1): 4.996}, fcFirst(2),
			&wire.SpendChip{Today: 5, Yesterday: 5, Direction: wire.ChipDirectionEqual}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := Chip(tc.days, tc.first, fcNow)
			switch {
			case tc.want == nil && got != nil:
				t.Errorf("chip = %+v, want none", *got)
			case tc.want != nil && (got == nil || *got != *tc.want):
				t.Errorf("chip = %v, want %+v", got, *tc.want)
			}
		})
	}
}

func TestChipOfADailyLimit(t *testing.T) {
	days := map[string]float64{fcDay(0): 3, fcDay(1): 1}
	if got := Chip(days, fcFirst(2), fcNow); got == nil || got.Direction != wire.ChipDirectionUp {
		t.Errorf("chip = %v, want up", got)
	}
}

func fcLimit() wire.SpendLimit {
	return wire.SpendLimit{Used: 36, Limit: 100, Percent: 36, Period: wire.SpendPeriodMonthly,
		ResetsAt: fcNow.Add(10 * 24 * time.Hour).Unix()}
}

// fcDays has 10 per day over the last three full days.
func fcDays() map[string]float64 {
	return map[string]float64{fcDay(1): 10, fcDay(2): 10, fcDay(3): 10}
}

func TestForecastNone(t *testing.T) {
	tests := []struct {
		name  string
		edit  func(*wire.SpendLimit)
		first int64
	}{
		{"daily period", func(l *wire.SpendLimit) { l.Period = wire.SpendPeriodDaily }, fcFirst(4)},
		{"no readable reset", func(l *wire.SpendLimit) { l.ResetsAt = 0 }, fcFirst(4)},
		{"reset passed", func(l *wire.SpendLimit) { l.ResetsAt = fcNow.Add(-time.Hour).Unix() }, fcFirst(4)},
		{"reached", func(l *wire.SpendLimit) { l.Used = 100; l.Reached = true }, fcFirst(4)},
		{"reached with one day of data", func(l *wire.SpendLimit) { l.Used = 100; l.Reached = true }, fcFirst(1)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := fcLimit()
			tc.edit(&l)
			if got := Forecast(fcDays(), tc.first, l, fcNow); got.Status != wire.ForecastStatusNone {
				t.Errorf("status = %q, want none", got.Status)
			}
		})
	}
}

func TestForecastNeedsDataUnderThreeFullDays(t *testing.T) {
	if got := Forecast(fcDays(), fcFirst(3), fcLimit(), fcNow); got.Status != wire.ForecastStatusNeedsData {
		t.Errorf("status = %q, want needs_data", got.Status)
	}
}

func TestForecastProjected(t *testing.T) {
	got := Forecast(fcDays(), fcFirst(4), fcLimit(), fcNow)
	// 36 + 10/day * 10 days = 136.
	want := wire.SpendForecast{Status: wire.ForecastStatusProjected, Pace: 10, AtReset: 136,
		RunsOutAt: fcNow.Add(6*24*time.Hour + 9*time.Hour + 36*time.Minute).Unix()}
	if got != want {
		t.Errorf("forecast = %+v, want %+v", got, want)
	}
}

func TestForecastBelowTheLimitHasNoRunOut(t *testing.T) {
	l := fcLimit()
	l.Limit = 300
	got := Forecast(fcDays(), fcFirst(4), l, fcNow)
	if got.AtReset != 45 || got.RunsOutAt != 0 {
		t.Errorf("forecast = %+v, want 45%% and no run-out", got)
	}
}

func TestForecastPaceOfZeroKeepsThePrintedPercent(t *testing.T) {
	l := fcLimit()
	l.Percent = 37
	got := Forecast(nil, fcFirst(4), l, fcNow)
	if got.Status != wire.ForecastStatusProjected || got.Pace != 0 || got.AtReset != 37 || got.RunsOutAt != 0 {
		t.Errorf("forecast = %+v, want projected, pace 0, 37%%, no run-out", got)
	}
}

func TestForecastPaceAveragesAtMostSevenDays(t *testing.T) {
	days := map[string]float64{fcDay(8): 1000}
	for i := 1; i <= 7; i++ {
		days[fcDay(i)] = 7
	}
	if got := Forecast(days, fcFirst(9), fcLimit(), fcNow); got.Pace != 7 {
		t.Errorf("pace = %v, want 7", got.Pace)
	}
}

func TestForecastAfterACurrencyChangeUsesOnlyTheNewCurrency(t *testing.T) {
	at := func(daysAgo int) int64 { return fcFirst(daysAgo) }
	reset := fcNow.Add(10 * 24 * time.Hour).Unix()
	samples := []Sample{
		{Used: 500, Limit: 1000, Symbol: "€", ResetsAt: reset, ReceivedAt: at(6)},
		{Used: 900, Limit: 1000, Symbol: "€", ResetsAt: reset, ReceivedAt: at(5)},
		{Used: 0, Limit: 100, Symbol: "$", ResetsAt: reset, ReceivedAt: at(4)},
		{Used: 10, Limit: 100, Symbol: "$", ResetsAt: reset, ReceivedAt: at(3)},
		{Used: 20, Limit: 100, Symbol: "$", ResetsAt: reset, ReceivedAt: at(2)},
		{Used: 30, Limit: 100, Symbol: "$", ResetsAt: reset, ReceivedAt: at(1)},
	}
	days, first := DailyAmounts(samples)
	if got := Forecast(days, first, fcLimit(), fcNow); got.Pace != 10 || got.Status != wire.ForecastStatusProjected {
		t.Errorf("forecast = %+v, want pace 10 from the new currency only", got)
	}
}

func TestForecastAfterAChangedLimitKeepsAmountsAndUsesTheNewLimit(t *testing.T) {
	reset := fcNow.Add(10 * 24 * time.Hour).Unix()
	var samples []Sample
	for i, used := range []float64{0, 10, 20, 30} {
		lim := 100.0
		if i >= 2 {
			lim = 200
		}
		samples = append(samples, Sample{Used: used, Limit: lim, Symbol: "$", ResetsAt: reset, ReceivedAt: fcFirst(4 - i)})
	}
	days, first := DailyAmounts(samples)
	l := fcLimit()
	l.Limit = 200
	l.Percent = 18
	got := Forecast(days, first, l, fcNow)
	// 36 + 10 * 10 = 136 of 200.
	if got.Pace != 10 || got.AtReset != 68 || got.RunsOutAt != 0 {
		t.Errorf("forecast = %+v, want pace 10, 68%%, no run-out", got)
	}
}
