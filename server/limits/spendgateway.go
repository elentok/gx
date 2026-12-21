package limits

import (
	"cmp"
	"slices"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
)

// The gateway card has no 5-hour or weekly span, so its bar comes from the
// period: daily is limitFiveHourBar, weekly limitWeeklyBar, monthly this.
const limitMonthlyBar = 24 * time.Hour

// GatewayInfo is what the gateway card shows besides the line: the stored
// limit's numbers for the current period, the symbol and period for a past one.
type GatewayInfo struct {
	Used, Limit float64
	Symbol      string
	Period      spendwire.SpendPeriod
	SampleAt    time.Time

	// HasReading is false for a period with no sample in the newest symbol.
	// Used and Limit are then 0. SpanStart and SpanEnd are the share span:
	// the whole period when there is no reading. EarlyReset says the span
	// starts at the last sample before the latest drop.
	HasReading         bool
	SpanStart, SpanEnd time.Time
	EarlyReset         bool
}

// fillHead sets the head numbers of one period (current or past) from the
// samples inside [l.Start, l.End), in the newest sample's symbol.
// It is the only place that sets them, and the period, symbol and bar come
// from the period's own readings, not the stored limit.
func (r *gatewayReadings) fillHead(l *SpendLimit) {
	reset := l.End.Unix()
	if n := len(l.readings); n > 0 {
		reset = l.readings[n-1].ResetsAt
	}
	p := r.periodAt(reset)
	l.Bar = p.bar()
	info := &GatewayInfo{Symbol: p.symbol, Period: p.period, SpanStart: l.Start, SpanEnd: l.End}
	l.Gateway = info
	var in []spendlimit.Sample
	for _, s := range r.raw {
		// The period is the reset time a sample reports, not when it arrived:
		// a late sample of a cut period still belongs to it.
		if s.Symbol == p.symbol && abs64(r.startOf(time.Unix(s.ResetsAt, 0)).Unix()-l.Start.Unix()) <= limitResetMergeSeconds {
			in = append(in, s)
		}
	}
	if len(in) == 0 {
		return
	}
	last := in[len(in)-1]
	info.HasReading, info.Used, info.Limit = true, last.Used, last.Limit
	info.SampleAt = time.Unix(last.ReceivedAt, 0)
	info.SpanEnd = minTime(info.SampleAt, l.End)
	for i := len(in) - 1; i > 0; i-- {
		if in[i].Used < in[i-1].Used {
			info.EarlyReset = true
			info.SpanStart = maxTime(time.Unix(in[i-1].ReceivedAt, 0), l.Start)
			break
		}
	}
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func maxTime(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// Gateway is the Spend limit a gateway machine stored plus its saved samples.
// A nil Limit means no gateway card and no past periods.
type Gateway struct {
	Limit   *spendwire.SpendLimit
	Samples []spendlimit.Sample
}

const gatewayNoCard = "The gateway limit has no period, reset time or amount, so there is no gateway card."

func (g Gateway) usable() bool {
	return g.Limit != nil && g.Limit.Period != "" && g.Limit.ResetsAt != 0 && g.Limit.Limit > 0
}

func (p gatewayPeriod) bar() time.Duration {
	switch p.period {
	case spendwire.SpendPeriodDaily:
		return limitFiveHourBar
	case spendwire.SpendPeriodWeekly:
		return limitWeeklyBar
	}
	return limitMonthlyBar
}

// gatewayCard is the gateway's current period card, with the stored limit as
// the newest reading. A stored limit that cannot make a card gives the reason.
func gatewayCard(g Gateway, now time.Time, spend func(from, to time.Time) (float64, error)) (*SpendLimit, string, error) {
	if g.Limit == nil {
		return nil, "", nil
	}
	if !g.usable() {
		return nil, gatewayNoCard, nil
	}
	r := newGatewayReadings(g)
	latest, _ := r.Latest(wire.LimitIDClaudeGateway)
	l, err := spendLimit(wire.LimitIDClaudeGateway, r.startOf, r.periods[len(r.periods)-1].bar(), r.Samples(wire.LimitIDClaudeGateway), latest, now, spend)
	if err != nil {
		return nil, "", err
	}
	r.fillHead(&l)
	return &l, "", nil
}

// PastGatewayBounds lists the gateway's past periods, newest first, without lines.
func PastGatewayBounds(g Gateway, firstSpend, now time.Time) []SpendLimit {
	if !g.usable() {
		return nil
	}
	r := newGatewayReadings(g)
	past := PastSpendBounds(r, wire.LimitIDClaudeGateway, r.startOf, limitMonthlyBar, firstSpend, now)
	for i := range past {
		r.fillHead(&past[i])
	}
	return past
}

// gatewayReadings turns the gateway samples into limit readings, so the window
// engine of the 5-hour and weekly cards runs on them unchanged. A period's
// readings are percents of that period's own newest limit, so a limit raised
// later is never a drop, and a drop in Used shows as a "Reset early".
type gatewayReadings struct {
	raw     []spendlimit.Sample
	samples []wire.LimitSample
	periods []gatewayPeriod // oldest first
}

// gatewayPeriod is what a period's own newest sample reports.
type gatewayPeriod struct {
	reset  int64
	period spendwire.SpendPeriod
	symbol string
}

// periodAt is the period whose reset is the given one. A reset no sample has
// is a "No limit reading" period before the first reading and takes the
// first period's.
func (r *gatewayReadings) periodAt(reset int64) gatewayPeriod {
	for _, p := range r.periods {
		if abs64(p.reset-reset) <= limitResetMergeSeconds {
			return p
		}
	}
	return r.periods[0]
}

// rawSamples are the usable samples, oldest first, ending with the stored
// limit when no sample is as new.
func (g Gateway) rawSamples() []spendlimit.Sample {
	var raw []spendlimit.Sample
	for _, s := range g.Samples {
		if s.Period != "" && s.ResetsAt != 0 && s.Limit > 0 {
			raw = append(raw, s)
		}
	}
	if n := len(raw); n == 0 || raw[n-1].ReceivedAt < g.Limit.ReceivedAt {
		raw = append(raw, spendlimit.Sample{Used: g.Limit.Used, Limit: g.Limit.Limit, Symbol: g.Limit.Symbol,
			Period: g.Limit.Period, ResetsAt: g.Limit.ResetsAt, ReceivedAt: g.Limit.ReceivedAt})
	}
	return raw
}

func newGatewayReadings(g Gateway) *gatewayReadings {
	raw := g.rawSamples()
	r := &gatewayReadings{raw: raw}
	// Group by reset time, whatever order the samples arrived in, so a late
	// sample of an old period stays in that period.
	byReset := slices.Clone(raw)
	slices.SortStableFunc(byReset, func(a, b spendlimit.Sample) int { return cmp.Compare(a.ResetsAt, b.ResetsAt) })
	for start := 0; start < len(byReset); {
		end := start + 1
		for end < len(byReset) && abs64(byReset[end].ResetsAt-byReset[end-1].ResetsAt) <= limitResetMergeSeconds {
			end++
		}
		group := byReset[start:end]
		slices.SortStableFunc(group, func(a, b spendlimit.Sample) int { return cmp.Compare(a.ReceivedAt, b.ReceivedAt) })
		newest := group[len(group)-1]
		r.periods = append(r.periods, gatewayPeriod{reset: newest.ResetsAt, period: newest.Period, symbol: newest.Symbol})
		for _, s := range group {
			if s.Symbol == newest.Symbol {
				r.samples = append(r.samples, wire.LimitSample{LimitID: wire.LimitIDClaudeGateway,
					UsedPercentage: s.Used / newest.Limit * 100, ResetsAt: s.ResetsAt, ReceivedAt: s.ReceivedAt})
			}
		}
		start = end
	}
	return r
}

func abs64(n int64) int64 { return max(n, -n) }

func (r *gatewayReadings) Samples(string) []wire.LimitSample { return r.samples }

func (r *gatewayReadings) Latest(string) (wire.LimitSample, bool) {
	if len(r.samples) == 0 {
		return wire.LimitSample{}, false
	}
	return r.samples[len(r.samples)-1], true
}

// startOf is the period start rule: a known period's reset minus its own
// period. A reset no sample has is a back-to-back "No limit reading" period
// before the first reading. A monthly one is clamped from the first reset's
// day, once, so Mar 31 steps to Feb 28, Jan 31, Dec 31 and not Jan 28.
func (r *gatewayReadings) startOf(reset time.Time) time.Time {
	first := r.periods[0]
	for _, p := range r.periods {
		if abs64(p.reset-reset.Unix()) <= limitResetMergeSeconds {
			return spendlimit.PeriodStart(p.period, reset)
		}
	}
	if first.period != spendwire.SpendPeriodMonthly {
		return spendlimit.PeriodStart(first.period, reset)
	}
	anchor := time.Unix(first.reset, 0).UTC()
	y, m, _ := reset.UTC().Date()
	d := min(anchor.Day(), time.Date(y, m, 0, 0, 0, 0, 0, time.UTC).Day())
	return time.Date(y, m-1, d, anchor.Hour(), anchor.Minute(), anchor.Second(), 0, time.UTC)
}
