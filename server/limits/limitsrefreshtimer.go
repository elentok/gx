package limits

import (
	"context"
	"time"

	"github.com/elentok/gx/server/wire"
)

// defaultReadInterval is the slow rate of the reading timer; the fast rate is
// half of it.
const defaultReadInterval = 30 * time.Minute

// fastReadAbove is the used percentage a window must be strictly above for the
// fast rate.
const fastReadAbove = 85

// KeepRefreshed reads both providers on their shared timer until ctx ends. It
// asks for one wake-up per interval, and a reading anyone else takes restarts
// the interval. A negative interval turns it off.
func (l *Limits) KeepRefreshed(ctx context.Context) {
	if l.cfg.ReadInterval < 0 {
		return
	}
	due := l.dueAfter(l.lastAttempt())
	for ctx.Err() == nil {
		if wait := due.Sub(l.cfg.ReadNow()); wait > 0 {
			select {
			case <-ctx.Done():
			case <-l.refresher.attempted:
				due = l.dueAfter(l.lastAttempt())
			case <-l.cfg.ReadAfter(wait):
			}
			continue
		}
		got, err := l.Refresh(ctx)
		if err != nil {
			return
		}
		// The timer's own attempt is handled here, not as another's.
		select {
		case <-l.refresher.attempted:
		default:
		}
		// A skip saves no attempt, so the saved one would be due again at once.
		if got.skipped() {
			due = l.dueAfter(l.cfg.ReadNow())
		} else {
			due = l.dueAfter(l.lastAttempt())
		}
	}
}

func (l *Limits) lastAttempt() time.Time {
	return time.Unix(l.readStatus().state.LastAttempt, 0)
}

// dueAfter is one interval after from, at the rate the stored numbers ask for. A
// from ahead of the clock counts as now.
func (l *Limits) dueAfter(from time.Time) time.Time {
	now := l.cfg.ReadNow()
	if from.After(now) {
		from = now
	}
	interval := l.cfg.ReadInterval
	if interval == 0 {
		interval = defaultReadInterval
	}
	switch {
	case l.spendHoldOn(now):
		interval /= 6
	case nearLimit(l.store.read()) || nearLimit(l.codexWindows()) || l.nearSpend(now):
		interval /= 2
	}
	return from.Add(interval)
}

// spendHoldOn asks the same check the usage gate and Override use.
func (l *Limits) spendHoldOn(now time.Time) bool {
	_, on := l.spend.HoldOn(now)
	return on
}

// nearSpend is whether the spend warning applies or the stored spend percent is
// strictly above fastReadAbove, also past its reset time.
func (l *Limits) nearSpend(now time.Time) bool {
	b := l.spend.Block(now, l.settings.Load().SpendWarnBelow)
	return b != nil && (b.Warning || b.Percent > fastReadAbove)
}

func nearLimit(windows wire.LimitsReport) bool {
	for _, w := range []*wire.LimitWindow{windows.FiveHour, windows.SevenDay} {
		if w != nil && w.UsedPercentage > fastReadAbove {
			return true
		}
	}
	return false
}
