package spendlimitseed

import (
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// HistoryShape is the shape with spend history and a reset, NoPeriodShape the
// one with the same amounts and neither.
const (
	HistoryShape  = "history"
	NoPeriodShape = "no-period"
)

// historyUsed is the amount used at noon on D-15 to D-1; today's is the text's.
var historyUsed = []float64{66.17, 76.17, 86.17, 96.17, 106.17, 116.17, 126.17, 136.17, 144.17, 150.67, 159.92, 167.80, 177.80, 185.80, 206.80}

// HistoryResetDays is how far ahead the history shape's reset is.
const HistoryResetDays = 12

// historySamples is one sample a local day at 12:00 for D-15 to D-1, then
// today's at now. The reset is the text's, computed the same way, so no sample
// reads as a moved reset.
func historySamples(shape string, now time.Time) []spendlimit.Sample {
	var reset int64
	period := wire.SpendPeriod("")
	if shape == HistoryShape {
		reset, period = now.AddDate(0, 0, HistoryResetDays).Truncate(time.Hour).Unix(), wire.SpendPeriodMonthly
	}
	y, m, d := now.Date()
	at := func(used float64, t time.Time) spendlimit.Sample {
		return spendlimit.Sample{Used: used, Limit: 250, Symbol: "$", Period: period, ResetsAt: reset, ReceivedAt: t.Unix()}
	}
	out := make([]spendlimit.Sample, 0, len(historyUsed)+1)
	for i, used := range historyUsed {
		out = append(out, at(used, time.Date(y, m, d-len(historyUsed)+i, 12, 0, 0, 0, now.Location())))
	}
	return append(out, at(215.13, now))
}

// seedHistory writes the spend history of the shapes that have one.
func seedHistory(stateDir, shape string, now time.Time) error {
	if g, ok := gateways[shape]; ok {
		if g.samples == nil {
			return nil
		}
		return spendlimit.SeedHistory(stateDir, g.samples(now))
	}
	if shape != HistoryShape && shape != NoPeriodShape {
		return nil
	}
	return spendlimit.SeedHistory(stateDir, historySamples(shape, now))
}
