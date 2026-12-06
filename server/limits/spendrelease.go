package limits

import (
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/runs"
)

// releaseOnRoom asks each held Claude run to continue when the stored Spend
// limit shows more room than the numbers its hold began with. Call it after a
// good Claude reading was stored.
func (l *Limits) releaseOnRoom() {
	if l.registry == nil {
		return
	}
	now := l.spend.Block(l.cfg.ReadNow(), 0)
	for _, t := range l.registry.RateLimitedRuns() {
		if !IsCodexRun(t.Run) && spendlimit.MoreRoom(t.HoldSpend(), now) {
			runs.ReleaseRateLimit(l.registry, t.Address)
		}
	}
}

// releaseAllClaude asks every held Claude run to continue, for an Override
// that lifted the spend hold.
func (l *Limits) releaseAllClaude() {
	if l.registry == nil {
		return
	}
	for _, t := range l.registry.RateLimitedRuns() {
		if !IsCodexRun(t.Run) {
			runs.ReleaseRateLimit(l.registry, t.Address)
		}
	}
}
