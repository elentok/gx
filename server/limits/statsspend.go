package limits

import (
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
)

// spendStats answers the claude_spend block. Limits embeds it so the stats read
// model reaches it through Limits without a method of its own there.
type spendStats struct {
	store     *spendlimit.Store
	hist      *spendlimit.History
	warnBelow func() float64
}

// SpendStats is the claude_spend block over the window; now drives the
// forecast and the reset-time marks.
func (s spendStats) SpendStats(win StatsWindow, now time.Time) spendwire.StatsSpend {
	return spendlimit.BuildStats(s.hist.Samples(), s.store.Block(now, s.warnBelow()), win.Days, now)
}
