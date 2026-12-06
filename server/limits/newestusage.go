package limits

import (
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
)

// NewestWindow is the most recently seen number of one usage window.
type NewestWindow struct {
	Name           string
	UsedPercentage float64
	ResetsAt       int64
}

// NewestUsage is a harness's usage windows; nil is a window no source has.
type NewestUsage struct {
	FiveHour, Weekly *NewestWindow
	// Spend is the stored Spend limit as a window, nil when none is stored or
	// the harness is Codex. A zero ResetsAt means the reset time is unknown.
	Spend *NewestWindow
}

// newestSpend is the stored Spend limit as a window.
func newestSpend(store *spendlimit.Store, now time.Time) *NewestWindow {
	b := store.Block(now, 0)
	if b == nil {
		return nil
	}
	return &NewestWindow{Name: "spend limit", UsedPercentage: float64(b.Percent), ResetsAt: b.ResetsAt}
}

// NewestUsage takes each window from the usage sample or the timed reading,
// whichever saw it last. Unlike UsageGate it applies no limit and no override.
func (l *Limits) NewestUsage(agentKind agent.AgentKind) NewestUsage {
	var spend *NewestWindow
	if agentKind != agent.AgentCodex {
		spend = newestSpend(l.spend, l.spendNow())
	}
	samples, _ := l.usageFor(agentKind)
	if samples == nil {
		return NewestUsage{Spend: spend}
	}
	var reading wire.LimitsReport
	if agentKind == agent.AgentCodex {
		reading = l.codexWindows()
	} else {
		reading = l.store.read()
	}
	var rec nativerunner.UsageRecord
	samples.mu.Lock()
	if samples.sample != nil {
		rec = *samples.sample
	}
	samples.mu.Unlock()
	seen := rec.SeenAt.Unix()
	return NewestUsage{
		FiveHour: newerWindow("5-hour", rec.FiveHour, seen, reading.FiveHour),
		Weekly:   newerWindow("weekly", rec.SevenDay, seen, reading.SevenDay),
		Spend:    spend,
	}
}

// newerWindow keeps the sample window's own name; a reading's window is named by
// its slot.
func newerWindow(slot string, sample *nativerunner.UsageWindow, seen int64, reading *wire.LimitWindow) *NewestWindow {
	if reading != nil && (sample == nil || reading.ReceivedAt > seen) {
		return &NewestWindow{Name: slot, UsedPercentage: reading.UsedPercentage, ResetsAt: reading.ResetsAt}
	}
	if sample == nil {
		return nil
	}
	if sample.Name != "" {
		slot = sample.Name
	}
	return &NewestWindow{Name: slot, UsedPercentage: sample.UsedPercentage, ResetsAt: sample.ResetsAt}
}
