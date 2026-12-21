package stats

import (
	"strconv"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

func inUTC(t *testing.T) {
	t.Helper()
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })
}

func at(m time.Month, d, h, min int) time.Time {
	return time.Date(2026, m, d, h, min, 0, 0, time.UTC)
}

// claudeDays is one Claude record of the given dollars at 06:00 UTC on each day
// from..to of March.
func claudeDays(from, to int, group string, dollars float64) []gwRecord {
	var out []gwRecord
	for d := from; d <= to; d++ {
		out = append(out, gwRecord{spendstore.HarnessClaude, group, utc(3, d, 6), dollars})
	}
	return out
}

// weekly is the gateway sample of the week March 7 03:00 to March 14 03:00.
func weekly(recv time.Time, used float64) spendlimit.Sample {
	return gwSample(spendwire.SpendPeriodWeekly, utc(3, 14, 3), recv, used)
}

func shareRig(t *testing.T, samples []spendlimit.Sample, records []gwRecord) *Stats {
	t.Helper()
	inUTC(t)
	g := limits.Gateway{Limit: gwStored(samples[len(samples)-1]), Samples: samples}
	return gatewayRig(t, g, records...)
}

func TestSpendRead_GatewayShareIsTotalOverUsedUpToTheSample(t *testing.T) {
	recv := at(3, 10, 11, 0)
	s := shareRig(t, []spendlimit.Sample{weekly(recv, 80)}, claudeDays(7, 10, "Design", 10))
	w := gwWindow(t, s, "", nil, at(3, 10, 12, 0))
	h := w.Gateway
	if h.Used != 80 || h.Total != 40 || !h.HasShare || h.Share != 50 || h.Early || w.AtLeast {
		t.Fatalf("got used=%v total=%v share=%v/%v early=%v atLeast=%v", h.Used, h.Total, h.HasShare, h.Share, h.Early, w.AtLeast)
	}
	if !h.SpanStart.Equal(utc(3, 7, 3)) || !h.SpanEnd.Equal(recv) {
		t.Errorf("span %v to %v", h.SpanStart, h.SpanEnd)
	}
}

func TestSpendRead_GatewayEarlyResetStartsTheSpanAtTheLastSampleBeforeTheDrop(t *testing.T) {
	samples := []spendlimit.Sample{weekly(at(3, 8, 10, 0), 60), weekly(at(3, 9, 10, 0), 10), weekly(at(3, 10, 11, 0), 20)}
	s := shareRig(t, samples, claudeDays(7, 10, "Design", 10))
	w := gwWindow(t, s, "", nil, at(3, 10, 12, 0))
	// 3/8 06:00 is before the span; 3/9 and 3/10 count.
	h := w.Gateway
	if !h.Early || !h.SpanStart.Equal(at(3, 8, 10, 0)) || h.Total != 20 || h.Share != 100 || !h.HasShare {
		t.Fatalf("got early=%v start=%v total=%v share=%d", h.Early, h.SpanStart, h.Total, h.Share)
	}
}

func TestSpendRead_GatewayEarlyResetSpanNeverStartsBeforeThePeriod(t *testing.T) {
	// The drop is the first sample of the period: the sample before it belongs
	// to the previous period.
	prev := gwSample(spendwire.SpendPeriodWeekly, utc(3, 7, 3), at(3, 6, 10, 0), 90)
	samples := []spendlimit.Sample{prev, weekly(at(3, 8, 10, 0), 5)}
	w := gwWindow(t, shareRig(t, samples, claudeDays(6, 8, "Design", 10)), "", nil, at(3, 8, 12, 0))
	if w.Gateway.Early || !w.Gateway.SpanStart.Equal(utc(3, 7, 3)) {
		t.Fatalf("early=%v start=%v", w.Gateway.Early, w.Gateway.SpanStart)
	}
}

func TestSpendRead_GatewayEarlyResetSpanStartIsClampedToThePeriodStart(t *testing.T) {
	// The first sample reports this period's reset but was received before the
	// period began, so the span must start at the period, not at that sample.
	early := weekly(at(3, 6, 10, 0), 90)
	samples := []spendlimit.Sample{early, weekly(at(3, 8, 10, 0), 5)}
	w := gwWindow(t, shareRig(t, samples, claudeDays(6, 8, "Design", 10)), "", nil, at(3, 8, 12, 0))
	if !w.Gateway.Early || !w.Gateway.SpanStart.Equal(utc(3, 7, 3)) {
		t.Fatalf("early=%v start=%v", w.Gateway.Early, w.Gateway.SpanStart)
	}
}

func TestSpendRead_GatewayLastSampleWellBeforeTheResetEndsTheSpanAtTheSample(t *testing.T) {
	recv := at(3, 10, 11, 0)
	s := shareRig(t, []spendlimit.Sample{weekly(recv, 40)}, claudeDays(7, 12, "Design", 10))
	w := gwWindow(t, s, "", nil, at(3, 20, 0, 0)) // long past the reset
	if h := w.Gateway; !h.SpanEnd.Equal(recv) || h.Total != 40 || h.Share != 100 {
		t.Fatalf("end=%v total=%v share=%d", h.SpanEnd, h.Total, h.Share)
	}
}

func TestSpendRead_GatewayMovedResetThatCutThePeriodEndsTheSpanAtTheNextStart(t *testing.T) {
	// Week one resets Mar 14 03:00 but its last sample arrives Mar 12; a later
	// reset (Mar 18) starts the next period on Mar 11 03:00.
	a := weekly(at(3, 12, 10, 0), 40)
	b := gwSample(spendwire.SpendPeriodWeekly, utc(3, 18, 3), at(3, 12, 11, 0), 5)
	s := shareRig(t, []spendlimit.Sample{a, b}, claudeDays(7, 12, "Design", 10))
	step := wire.LimitIDClaudeGateway + "@" + strconv.FormatInt(utc(3, 7, 3).Unix(), 10)
	w := gwWindow(t, s, "", []string{step}, at(3, 15, 0, 0))
	if h := w.Gateway; !w.End.Equal(utc(3, 11, 3)) || !h.SpanEnd.Equal(utc(3, 11, 3)) || h.Total != 40 || h.Used != 40 {
		t.Fatalf("end=%v spanEnd=%v total=%v used=%v", w.End, h.SpanEnd, h.Total, h.Used)
	}
}

func TestSpendRead_GatewayMixedSymbolsUseOnlyTheNewestSymbol(t *testing.T) {
	eur := weekly(at(3, 8, 10, 0), 300)
	eur.Symbol = "€"
	// The € sample would be a drop to 20 if it counted.
	samples := []spendlimit.Sample{eur, weekly(at(3, 9, 10, 0), 50), weekly(at(3, 10, 11, 0), 60)}
	s := shareRig(t, samples, claudeDays(7, 10, "Design", 10))
	w := gwWindow(t, s, "", nil, at(3, 10, 12, 0))
	if h := w.Gateway; h.Early || h.Used != 60 || !h.SpanStart.Equal(utc(3, 7, 3)) || h.Share != 67 {
		t.Fatalf("early=%v used=%v start=%v share=%d", h.Early, h.Used, h.SpanStart, h.Share)
	}
}

func TestSpendRead_GatewayCoverageGapInsideTheSpanIsAtLeast(t *testing.T) {
	records := append(claudeDays(7, 8, "Design", 10), claudeDays(10, 10, "Design", 10)...) // 3/9 missing
	s := shareRig(t, []spendlimit.Sample{weekly(at(3, 10, 11, 0), 60)}, records)
	w := gwWindow(t, s, "", nil, at(3, 10, 12, 0))
	if !w.AtLeast || !w.Gateway.HasShare || w.Gateway.Share != 50 {
		t.Fatalf("atLeast=%v share=%d/%v", w.AtLeast, w.Gateway.Share, w.Gateway.HasShare)
	}
}

func TestSpendRead_GatewayCoverageGapOutsideTheSpanIsNotAtLeast(t *testing.T) {
	// Early reset on 3/9 10:00: the span is 3/9 to 3/10, and 3/7 and 3/8 have no records.
	samples := []spendlimit.Sample{weekly(at(3, 9, 10, 0), 60), weekly(at(3, 9, 11, 0), 10), weekly(at(3, 10, 11, 0), 20)}
	s := shareRig(t, samples, claudeDays(9, 10, "Design", 10))
	w := gwWindow(t, s, "", nil, at(3, 10, 12, 0))
	if w.AtLeast || !w.Gateway.Early {
		t.Fatalf("atLeast=%v early=%v", w.AtLeast, w.Gateway.Early)
	}
}

func TestSpendRead_GatewayUsedZeroHasNoShare(t *testing.T) {
	s := shareRig(t, []spendlimit.Sample{weekly(at(3, 10, 11, 0), 0)}, claudeDays(7, 10, "Design", 10))
	w := gwWindow(t, s, "", nil, at(3, 10, 12, 0))
	if h := w.Gateway; h.HasShare || h.Total != 40 || h.NoReading {
		t.Fatalf("share=%v total=%v noReading=%v", h.HasShare, h.Total, h.NoReading)
	}
}

func TestSpendRead_GatewayPeriodWithNoReadingHasTheWholePeriodTotalAndNoShare(t *testing.T) {
	inUTC(t)
	cur := weekly(at(3, 12, 11, 0), 30)
	cur.ResetsAt = utc(3, 21, 3).Unix() // the week of Mar 14 to 21
	g := limits.Gateway{Limit: gwStored(cur), Samples: []spendlimit.Sample{cur}}
	s := gatewayRig(t, g, claudeDays(7, 20, "Design", 10)...)
	step := wire.LimitIDClaudeGateway + "@" + strconv.FormatInt(utc(3, 7, 3).Unix(), 10)
	w := gwWindow(t, s, "", []string{step}, at(3, 15, 0, 0))
	if h := w.Gateway; !h.NoReading || h.HasShare || h.Total != 70 || !h.SpanEnd.Equal(utc(3, 14, 3)) {
		t.Fatalf("noReading=%v share=%v total=%v end=%v", h.NoReading, h.HasShare, h.Total, h.SpanEnd)
	}
}

func TestSpendRead_GatewayNonDollarSymbolHasNoShareAndOwnCurrencies(t *testing.T) {
	sample := weekly(at(3, 10, 11, 0), 80)
	sample.Symbol = "€"
	w := gwWindow(t, shareRig(t, []spendlimit.Sample{sample}, claudeDays(7, 10, "Design", 10)), "", nil, at(3, 10, 12, 0))
	if h := w.Gateway; h.HasShare || h.Symbol != "€" || h.Used != 80 || h.Total != 40 {
		t.Fatalf("share=%v symbol=%q used=%v total=%v", h.HasShare, h.Symbol, h.Used, h.Total)
	}
}

func TestSpendRead_GatewayGroupPickerFiltersBarsButNotTheShareTotal(t *testing.T) {
	records := append(claudeDays(7, 10, "Design", 10), claudeDays(7, 10, "Queue", 5)...)
	s := shareRig(t, []spendlimit.Sample{weekly(at(3, 10, 11, 0), 120)}, records)
	w := gwWindow(t, s, "Queue", nil, at(3, 10, 12, 0))
	if w.Total != 20 || w.Gateway.Total != 60 || w.Gateway.Share != 50 {
		t.Fatalf("bars total=%v gx total=%v share=%d", w.Total, w.Gateway.Total, w.Gateway.Share)
	}
}

func TestSpendRead_GatewayMonthlyOnThe31stStepsToTheSamePeriods(t *testing.T) {
	inUTC(t)
	mar := gwSample(spendwire.SpendPeriodMonthly, utc(3, 31, 3), utc(3, 20, 0), 30)
	apr := gwSample(spendwire.SpendPeriodMonthly, utc(4, 30, 3), utc(4, 20, 0), 50)
	g := limits.Gateway{Limit: gwStored(apr), Samples: []spendlimit.Sample{mar, apr}}
	s := gatewayRig(t, g, gwRecord{spendstore.HarnessClaude, "Design", utc(3, 10, 6), 15})
	now := at(5, 1, 0, 0)
	// Stepping back from the April card lands on the March period (Feb 28 to Mar 31).
	cur := gwWindow(t, s, "", nil, now)
	if cur.PreviousStart != utc(2, 28, 3).Unix() {
		t.Fatalf("previous start %d", cur.PreviousStart)
	}
	w := gwWindow(t, s, "", []string{wire.LimitIDClaudeGateway + "@" + strconv.FormatInt(cur.PreviousStart, 10)}, now)
	if h := w.Gateway; h.Used != 30 || h.Total != 15 || h.Share != 50 {
		t.Fatalf("used=%v total=%v share=%d", h.Used, h.Total, h.Share)
	}
}

// The share compares gx's dollars with the amount, so only a "$" period has one.
func TestSpendRead_GatewayPastPeriodKeepsItsOwnPeriodSymbolAndBar(t *testing.T) {
	inUTC(t)
	for _, c := range []struct{ past, stored string }{{"€", "$"}, {"$", "€"}} {
		t.Run(c.past+" under "+c.stored, func(t *testing.T) {
			old := gwSample(spendwire.SpendPeriodMonthly, utc(3, 31, 3), utc(3, 20, 0), 30)
			old.Symbol = c.past
			cur := gwSample(spendwire.SpendPeriodWeekly, utc(4, 14, 3), utc(4, 10, 0), 50)
			cur.Symbol = c.stored
			g := limits.Gateway{Limit: gwStored(cur), Samples: []spendlimit.Sample{old, cur}}
			s := gatewayRig(t, g, gwRecord{spendstore.HarnessClaude, "Design", utc(3, 10, 6), 15})
			now := at(4, 12, 0, 0)
			prev := gwWindow(t, s, "", nil, now).PreviousStart
			w := gwWindow(t, s, "", []string{wire.LimitIDClaudeGateway + "@" + strconv.FormatInt(prev, 10)}, now)
			wantShare := c.past == "$"
			if h := w.Gateway; h.NoReading || h.Used != 30 || h.Symbol != c.past || h.Period != "monthly" || w.BarMinutes != 1440 || h.Total != 15 || h.HasShare != wantShare || (wantShare && h.Share != 50) {
				t.Fatalf("got used=%v symbol=%q period=%q bar=%d total=%v hasShare=%v share=%d", h.Used, h.Symbol, h.Period, w.BarMinutes, h.Total, h.HasShare, h.Share)
			}
		})
	}
}

func TestSpendRead_GatewayShareInADSTMonthCountsRecordsByTime(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = ny
	t.Cleanup(func() { time.Local = old })

	cur := gwSample(spendwire.SpendPeriodMonthly, utc(4, 1, 0), utc(3, 20, 0), 50)
	g := limits.Gateway{Limit: gwStored(cur), Samples: []spendlimit.Sample{cur}}
	s := gatewayRig(t, g,
		gwRecord{spendstore.HarnessClaude, "Design", utc(3, 8, 6), 10},  // before spring forward
		gwRecord{spendstore.HarnessClaude, "Design", utc(3, 9, 6), 10},  // after
		gwRecord{spendstore.HarnessClaude, "Design", utc(3, 20, 1), 99}, // after the sample
	)
	var w statsspend.Window = gwWindow(t, s, "", nil, time.Date(2026, 3, 20, 12, 0, 0, 0, ny))
	if w.Gateway.Total != 20 || w.Gateway.Share != 40 {
		t.Fatalf("total=%v share=%d", w.Gateway.Total, w.Gateway.Share)
	}
}
