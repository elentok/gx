package limits

import (
	"net/http"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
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

// usageLimits builds one provider's rows from the windows it has.
func (l *Limits) usageLimits(windows wire.LimitsReport, fiveID, weeklyID string, now time.Time) wire.UsageLimits {
	var out wire.UsageLimits
	if windows.FiveHour != nil {
		out.FiveHour = l.usageLimitWindow(*windows.FiveHour, fiveID, false, now)
	}
	if windows.SevenDay != nil {
		out.SevenDay = l.usageLimitWindow(*windows.SevenDay, weeklyID, true, now)
	}
	return out
}

// codexSummary is nil when Codex has no window.
func (l *Limits) codexSummary(now time.Time) *wire.UsageLimits {
	windows := l.codexWindows()
	if windows == (wire.LimitsReport{}) {
		return nil
	}
	out := l.usageLimits(windows, wire.LimitIDCodex5h, wire.LimitIDCodexWeekly, now)
	return &out
}

// setReadState says how old u's numbers are and whether the last reading failed.
// readAt is the last accurate reading's time; before the first one, the newest
// received-at of u's windows, or spendAt (a stored Spend limit's), stands in.
// No window and no spendAt means no read state.
func setReadState(u *wire.UsageLimits, readAt int64, failed bool, spendAt int64) {
	hasSpend := spendAt != 0
	if u.FiveHour == nil && u.SevenDay == nil && !hasSpend {
		return
	}
	if readAt == 0 {
		readAt = spendAt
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
	now := time.Now()
	spend := l.spend.Block(now, l.settings.Load().SpendWarnBelow)
	mode := wire.UsageModeSpending
	var spendAt int64
	if spend != nil {
		spendAt = spend.ReceivedAt
		days, firstAt := spendlimit.DailyAmounts(l.spendHist.Samples())
		spend.Chip = spendlimit.Chip(days, firstAt, now)
		f := spendlimit.Forecast(days, firstAt, *spend, now)
		spend.Forecast = &f
	}
	if stored.FiveHour != nil || stored.SevenDay != nil || spend != nil {
		mode = wire.UsageModeLimits
	}
	claude := l.usageLimits(stored, wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, now)
	setReadState(&claude, status.state.ClaudeReadAt, status.claudeFailed, spendAt)
	codex := l.codexSummary(now)
	if codex != nil {
		setReadState(codex, status.state.CodexReadAt, status.codexFailed, 0)
	}
	sw := computeSpendWindows(l.spendNow(), l.spendDays())
	wire.WriteJSON(w, wire.UsageSummary{
		Mode:       mode,
		Limits:     claude,
		Codex:      codex,
		SpendLimit: spend,
		Reading:    reading,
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
