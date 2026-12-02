package limits

import (
	"net/http"
	"time"

	"github.com/elentok/gx/server/wire"
)

// usageLimitWindow builds a row from a window and, for a weekly limit, the
// history of limit id.
func (l *Limits) usageLimitWindow(w wire.LimitWindow, id string, weekly bool, now time.Time) *wire.UsageLimitWindow {
	row := &wire.UsageLimitWindow{LimitWindow: w}
	if !weekly {
		return row
	}
	samples := l.history.Samples(id)
	row.Chip = limitBurnChip(samples, now)
	f := limitForecast(samples, l.latestOr(id, w), now)
	row.Forecast = &f
	return row
}

// latestOr is the saved latest sample of limit id, or the live window w when
// none is saved.
func (l *Limits) latestOr(id string, w wire.LimitWindow) wire.LimitSample {
	if latest, ok := l.history.Latest(id); ok {
		return latest
	}
	return wire.LimitSample{UsedPercentage: w.UsedPercentage, ResetsAt: w.ResetsAt, ReceivedAt: w.ReceivedAt}
}

func (l *Limits) codexSummary(now time.Time) *wire.UsageLimits {
	var out wire.UsageLimits
	for _, c := range []struct {
		id     string
		weekly bool
		dst    **wire.UsageLimitWindow
	}{
		{wire.LimitIDCodex5h, false, &out.FiveHour},
		{wire.LimitIDCodexWeekly, true, &out.SevenDay},
	} {
		latest, ok := l.history.Latest(c.id)
		if !ok {
			continue
		}
		w := wire.LimitWindow{UsedPercentage: latest.UsedPercentage, ResetsAt: latest.ResetsAt, ReceivedAt: latest.ReceivedAt}
		*c.dst = l.usageLimitWindow(w, c.id, c.weekly, now)
	}
	if out.FiveHour == nil && out.SevenDay == nil {
		return nil
	}
	return &out
}

// setReadState says how old u's numbers are and whether the last reading failed.
// readAt is the last accurate reading's time; before the first one, the newest
// received-at of u's windows stands in. No window means no read state.
func setReadState(u *wire.UsageLimits, readAt int64, failed bool) {
	if u.FiveHour == nil && u.SevenDay == nil {
		return
	}
	if readAt == 0 {
		for _, w := range []*wire.UsageLimitWindow{u.FiveHour, u.SevenDay} {
			if w != nil {
				readAt = max(readAt, w.ReceivedAt)
			}
		}
	}
	u.ReadAt, u.Failed = readAt, failed
}

func (l *Limits) summaryRead(w http.ResponseWriter, _ *http.Request) {
	// Before the windows, so read_at is never newer than the numbers.
	status, reading := l.readSnapshot()
	stored := l.store.read()
	mode := wire.UsageModeSpending
	if stored.FiveHour != nil || stored.SevenDay != nil {
		mode = wire.UsageModeLimits
	}
	now := time.Now()
	var claude wire.UsageLimits
	if stored.FiveHour != nil {
		claude.FiveHour = l.usageLimitWindow(*stored.FiveHour, wire.LimitIDClaude5h, false, now)
	}
	if stored.SevenDay != nil {
		claude.SevenDay = l.usageLimitWindow(*stored.SevenDay, wire.LimitIDClaudeWeekly, true, now)
	}
	setReadState(&claude, status.state.ClaudeReadAt, status.claudeFailed)
	codex := l.codexSummary(now)
	if codex != nil {
		setReadState(codex, status.state.CodexReadAt, status.codexFailed)
	}
	sw := computeSpendWindows(l.spendNow(), l.spendDays())
	wire.WriteJSON(w, wire.UsageSummary{
		Mode:    mode,
		Limits:  claude,
		Codex:   codex,
		Reading: reading,
		Spend: wire.UsageSpend{
			Today:            sw.Today.Total,
			SinceSunday:      sw.Week.Total,
			SinceSundayShort: sw.Week.Short,
			SinceFirst:       sw.Month.Total,
			SinceFirstShort:  sw.Month.Short,
			FirstDay:         sw.First,
		},
	})
}
