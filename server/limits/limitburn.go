package limits

import (
	"math"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/limitburn"
)

// limitForecastMinDays is the full local days of history a forecast needs, and
// limitPaceDays caps the days the pace averages over.
const (
	limitForecastMinDays = 3
	limitPaceDays        = 7
)

// Claude can report the same reset time one second apart across reads.
const limitResetToleranceSeconds = 1

// limitBurnSeries is the burn of every local day seen in a limit's samples.
type limitBurnSeries struct {
	burn   map[string]float64
	resets map[string]bool
	first  time.Time // receive time of the first sample
	ok     bool
}

func limitDayKey(epoch int64) string {
	return time.Unix(epoch, 0).In(time.Local).Format(DayLayout)
}

// newLimitBurnSeries walks samples (oldest first). A rise inside a window is
// credited to the later sample's day. A fall adds no burn and lowers the
// baseline: a reading gx takes itself is the real state, even when lower. A
// reset time moving forward beyond the tolerance starts a window whose first
// sample counts in full. One moving backward beyond the tolerance only moves
// the baseline, even to a higher percentage: it adds no burn and marks no
// reset day. The first sample adds nothing: its percentage was used before gx
// saw it.
func newLimitBurnSeries(samples []wire.LimitSample) limitBurnSeries {
	s := limitBurnSeries{burn: map[string]float64{}, resets: map[string]bool{}}
	var prev wire.LimitSample
	for _, cur := range samples {
		if !s.ok {
			s.ok = true
			s.first = time.Unix(cur.ReceivedAt, 0)
			prev = cur
			continue
		}
		day := limitDayKey(cur.ReceivedAt)
		resetDelta := cur.ResetsAt - prev.ResetsAt
		switch {
		case resetDelta < -limitResetToleranceSeconds:
		case resetDelta > limitResetToleranceSeconds:
			s.burn[day] += cur.UsedPercentage
			s.resets[day] = true
		case cur.UsedPercentage > prev.UsedPercentage:
			s.burn[day] += cur.UsedPercentage - prev.UsedPercentage
		}
		prev = cur
	}
	return s
}

func limitDayStart(now time.Time, daysAgo int) time.Time {
	return time.Date(now.Year(), now.Month(), now.Day()-daysAgo, 0, 0, 0, 0, time.Local)
}

// fullDay reports whether the local day daysAgo starts on or after the first
// sample, so that all of it could have been seen.
func (s limitBurnSeries) fullDay(now time.Time, daysAgo int) bool {
	return s.ok && !limitDayStart(now, daysAgo).Before(s.first)
}

func (s limitBurnSeries) dayBurn(now time.Time, daysAgo int) float64 {
	return s.burn[limitDayStart(now, daysAgo).Format(DayLayout)]
}

// fullDays is the number of full local days before today, capped at limitPaceDays.
func (s limitBurnSeries) fullDays(now time.Time) int {
	n := 0
	for n < limitPaceDays && s.fullDay(now, n+1) {
		n++
	}
	return n
}

// limitBurnDays is the burn of each day of the window.
func limitBurnDays(samples []wire.LimitSample, win StatsWindow) []limitburn.LimitBurnDay {
	s := newLimitBurnSeries(samples)
	out := make([]limitburn.LimitBurnDay, len(win.Days))
	for i, day := range win.Days {
		key := day.Format(DayLayout)
		out[i] = limitburn.LimitBurnDay{
			Date:     key,
			Burn:     s.burn[key],
			NoData:   !s.ok || key < s.first.In(time.Local).Format(DayLayout),
			ResetDay: s.resets[key],
		}
	}
	return out
}

// limitBurnChip compares today so far with yesterday. It is nil until yesterday
// is a full local day on or after the first sample; a quiet day counts as 0.
func limitBurnChip(samples []wire.LimitSample, now time.Time) *limitburn.LimitBurnChip {
	s := newLimitBurnSeries(samples)
	if !s.fullDay(now, 1) {
		return nil
	}
	chip := &limitburn.LimitBurnChip{
		Today:     int(math.Round(s.dayBurn(now, 0))),
		Yesterday: int(math.Round(s.dayBurn(now, 1))),
	}
	switch {
	case chip.Today > chip.Yesterday:
		chip.Direction = limitburn.LimitChipUp
	case chip.Today < chip.Yesterday:
		chip.Direction = limitburn.LimitChipDown
	default:
		chip.Direction = limitburn.LimitChipEqual
	}
	return chip
}

// limitPace is the average burn per day over the last full local days (today
// excluded), and how many days that is.
func limitPace(samples []wire.LimitSample, now time.Time) (pace float64, days int) {
	s := newLimitBurnSeries(samples)
	days = s.fullDays(now)
	if days == 0 {
		return 0, 0
	}
	sum := 0.0
	for i := 1; i <= days; i++ {
		sum += s.dayBurn(now, i)
	}
	return sum / float64(days), days
}

// limitForecast is the forecast line of a weekly limit; latest is the newest
// reading, which may be newer than the last sample. Precedence: a past-reset
// row, then too little history, then a full bar, then a zero pace.
func limitForecast(samples []wire.LimitSample, latest wire.LimitSample, now time.Time) limitburn.LimitForecast {
	pace, days := limitPace(samples, now)
	none := limitburn.LimitForecast{Status: limitburn.LimitForecastNone, Pace: pace}
	if now.Unix() >= latest.ResetsAt {
		return none
	}
	if days < limitForecastMinDays {
		none.Status = limitburn.LimitForecastNeedsData
		return none
	}
	used := latest.UsedPercentage
	if used >= 100 {
		return none
	}
	f := limitburn.LimitForecast{Status: limitburn.LimitForecastProjected, Pace: pace, AtReset: int(math.Round(used))}
	if pace == 0 {
		return f
	}
	daysLeft := float64(latest.ResetsAt-now.Unix()) / 86400
	atReset := used + pace*daysLeft
	f.AtReset = int(math.Round(atReset))
	if atReset > 100 {
		f.RunsOutAt = now.Unix() + int64(math.Round((100-used)/pace*86400))
	}
	return f
}
