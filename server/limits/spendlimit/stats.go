package spendlimit

import (
	"time"

	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// BuildStats is the claude_spend block: samples oldest first, block the stored
// limit as Store.Block gives it (nil when none), days the range's local days
// and now the read time.
func BuildStats(samples []Sample, block *wire.SpendLimit, days []time.Time, now time.Time) wire.StatsSpend {
	out := wire.StatsSpend{Days: []wire.StatsSpendDay{}}
	if len(samples) == 0 {
		return out
	}
	var limit *wire.SpendLimit
	if block != nil {
		c := *block
		limit = &c
	}
	amounts, firstAt, f := Decorate(limit, samples, now)
	out.HasSamples = true
	out.Currency = samples[len(samples)-1].Symbol
	firstDay := time.Unix(firstAt, 0).In(time.Local).Format(dayLayout)
	withData := 0
	for _, d := range days {
		key := d.Format(dayLayout)
		day := wire.StatsSpendDay{Date: key, Amount: amounts[key], NoData: key < firstDay}
		out.Days = append(out.Days, day)
		if !day.NoData {
			withData++
			out.Sum += day.Amount
		}
	}
	if withData > 0 {
		out.Average = out.Sum / float64(withData)
		if withData < len(days) {
			out.StartDay = firstDay
		}
	}
	if pace, ok := Pace(amounts, firstAt, now); ok {
		out.WeekAverage = &pace
	}
	if limit == nil {
		return out
	}
	out.Limit, out.Forecast = limit, f
	for _, s := range currentPeriod(samples) {
		out.Samples = append(out.Samples, wire.StatsSpendSample{ReceivedAt: s.ReceivedAt, Used: s.Used})
	}
	if limit.Period != "" && limit.ResetsAt != 0 {
		out.AxisEnd = limit.ResetsAt
		out.AxisStart = PeriodStart(limit.Period, time.Unix(limit.ResetsAt, 0).UTC()).Unix()
	} else if len(out.Samples) > 0 {
		out.AxisStart = out.Samples[0].ReceivedAt
	}
	return out
}

// Decorate sets block's Chip and Forecast from the samples and returns what it
// computed on the way: the daily amounts, the first sample's time and the
// forecast. A nil block is left alone and gets no forecast.
func Decorate(block *wire.SpendLimit, samples []Sample, now time.Time) (map[string]float64, int64, *wire.SpendForecast) {
	amounts, firstAt := DailyAmounts(samples)
	if block == nil {
		return amounts, firstAt, nil
	}
	block.Chip = Chip(amounts, firstAt, now)
	f := Forecast(amounts, firstAt, *block, now)
	block.Forecast = &f
	return amounts, firstAt, &f
}

// currentPeriod is the samples in the newest sample's currency from the last
// one where the new-period rule says a period began.
func currentPeriod(samples []Sample) []Sample {
	symbol := samples[len(samples)-1].Symbol
	var cur []Sample
	var lastReset int64
	var lastUsed float64
	for _, s := range samples {
		if s.Symbol != symbol {
			continue
		}
		if len(cur) > 0 && newPeriod(lastReset, lastUsed, s.ResetsAt, s.Used) {
			cur = nil
		}
		cur = append(cur, s)
		if s.ResetsAt != 0 {
			lastReset = s.ResetsAt
		}
		lastUsed = s.Used
	}
	return cur
}

// PeriodStart is the start of the period that ends at reset, in UTC.
func PeriodStart(p wire.SpendPeriod, reset time.Time) time.Time {
	reset = reset.UTC()
	switch p {
	case wire.SpendPeriodWeekly:
		return reset.AddDate(0, 0, -7)
	case wire.SpendPeriodMonthly:
		// AddDate would overflow into the next month (Mar 31 -> Mar 3).
		y, m, d := reset.Date()
		d = min(d, time.Date(y, m, 0, 0, 0, 0, 0, reset.Location()).Day())
		return time.Date(y, m-1, d, reset.Hour(), reset.Minute(), reset.Second(), reset.Nanosecond(), reset.Location())
	}
	return reset.AddDate(0, 0, -1)
}
