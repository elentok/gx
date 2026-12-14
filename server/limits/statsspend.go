package limits

import (
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
)

// spendStats answers the claude_spend block. Limits embeds it so the stats read
// model reaches it through Limits without a method of its own there.
type spendStats struct {
	store     *spendlimit.Store
	hist      *spendlimit.History
	warnBelow func() float64
	readings  limitReadings
}

// SpendWindows answers the Spend page from the live reading history.
func (s spendStats) SpendWindows(now time.Time, spend func(harness string, from, to time.Time) (float64, error)) ([]SpendHarness, error) {
	return SpendWindows(s.readings, s.gateway(now), now, spend)
}

func (s spendStats) gateway(now time.Time) Gateway {
	return Gateway{Limit: s.store.Block(now, s.warnBelow()), Samples: s.hist.Samples()}
}

// PastSpendBounds lists the past windows of one limit, newest first, without
// lines or dollars.
func (s spendStats) PastSpendBounds(id string, firstSpend, now time.Time) []SpendLimit {
	if id == wire.LimitIDClaudeGateway {
		return PastGatewayBounds(s.gateway(now), firstSpend, now)
	}
	startOf, bar := spanStart(limitWeeklySpan), limitWeeklyBar
	if id == wire.LimitIDClaude5h || id == wire.LimitIDCodex5h {
		startOf, bar = spanStart(limitFiveHourSpan), limitFiveHourBar
	}
	return PastSpendBounds(s.readings, id, startOf, bar, firstSpend, now)
}

// FillPastSpend adds the line and dollars to one past window.
func (s spendStats) FillPastSpend(l SpendLimit, spend func(from, to time.Time) (float64, error)) (SpendLimit, error) {
	err := l.FillPast(spend)
	return l, err
}

// SpendStats is the claude_spend block over the window; now drives the
// forecast and the reset-time marks.
func (s spendStats) SpendStats(win StatsWindow, now time.Time) spendwire.StatsSpend {
	return spendlimit.BuildStats(s.hist.Samples(), s.store.Block(now, s.warnBelow()), win.Days, now)
}
