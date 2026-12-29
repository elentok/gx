package limits

import (
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/limitburn"
	"github.com/elentok/gx/server/wire/statspage"
)

func newStatsLimitBurn(n int) statspage.StatsLimitBurn {
	return statspage.StatsLimitBurn{Days: make([]limitburn.LimitBurnDay, n)}
}

// NewStatsLimitBurns is the all-zero burn of every limit over n days.
func NewStatsLimitBurns(n int) statspage.StatsLimitBurns {
	return statspage.StatsLimitBurns{
		Claude5h: newStatsLimitBurn(n), ClaudeWeekly: newStatsLimitBurn(n),
		Codex5h: newStatsLimitBurn(n), CodexWeekly: newStatsLimitBurn(n),
	}
}

// buildLimitBurn adds a forecast from forecastFrom when it is non-nil.
func buildLimitBurn(samples []wire.LimitSample, forecastFrom *wire.LimitSample, win StatsWindow, now time.Time) statspage.StatsLimitBurn {
	out := statspage.StatsLimitBurn{Days: limitBurnDays(samples, win)}
	for _, sample := range samples {
		at := time.Unix(sample.ReceivedAt, 0)
		bucket := win.Bucket(at)
		if bucket < 0 {
			continue
		}
		start := win.Days[bucket]
		length := start.AddDate(0, 0, 1).Sub(start)
		out.Readings = append(out.Readings, statspage.StatsQuotaReading{
			DayOffset:      float64(bucket) + float64(at.Sub(start))/float64(length),
			UsedPercentage: sample.UsedPercentage,
		})
	}
	withData := 0
	for _, d := range out.Days {
		if d.NoData {
			continue
		}
		withData++
		out.Sum += d.Burn
	}
	if withData > 0 {
		out.Average = out.Sum / float64(withData)
		if withData < len(win.Days) {
			out.StartDay = limitDayKey(samples[0].ReceivedAt)
		}
	}
	if forecastFrom != nil {
		f := limitForecast(samples, *forecastFrom, now)
		out.Forecast = &f
	}
	return out
}

// BurnStats is the burn of each limit over the window; now drives the forecast.
func (l *Limits) BurnStats(win StatsWindow, now time.Time) statspage.StatsLimitBurns {
	build := func(id string, forecastFrom *wire.LimitSample) statspage.StatsLimitBurn {
		return buildLimitBurn(l.history.Samples(id), forecastFrom, win, now)
	}
	// The menu forecasts Claude weekly from the live window when no sample is
	// saved; Stats does the same. Codex has no live window, so it needs a sample.
	var claudeWeekly, codexWeekly *wire.LimitSample
	if s, ok := l.history.Latest(wire.LimitIDClaudeWeekly); ok {
		claudeWeekly = &s
	} else if live := l.store.read().SevenDay; live != nil {
		s := l.latestOr(wire.LimitIDClaudeWeekly, *live)
		claudeWeekly = &s
	}
	if s, ok := l.history.Latest(wire.LimitIDCodexWeekly); ok {
		codexWeekly = &s
	}
	return statspage.StatsLimitBurns{
		Claude5h:     build(wire.LimitIDClaude5h, nil),
		ClaudeWeekly: build(wire.LimitIDClaudeWeekly, claudeWeekly),
		Codex5h:      build(wire.LimitIDCodex5h, nil),
		CodexWeekly:  build(wire.LimitIDCodexWeekly, codexWeekly),
	}
}
