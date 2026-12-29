package stats

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

// noLimitReadings is the 5-hour and weekly history of a machine that has none.
type noLimitReadings struct{}

func (noLimitReadings) Samples(string) []wire.LimitSample      { return nil }
func (noLimitReadings) Latest(string) (wire.LimitSample, bool) { return wire.LimitSample{}, false }

// gatewayReadings serves the gateway card through the real limits code.
type gatewayReadings struct{ g limits.Gateway }

func (r gatewayReadings) SpendWindows(now time.Time, spend func(harness string, from, to time.Time) (float64, error)) ([]limits.SpendHarness, error) {
	return limits.SpendWindows(noLimitReadings{}, r.g, now, spend)
}

func (r gatewayReadings) PastSpendBounds(id string, first, now time.Time) []limits.SpendLimit {
	if id != wire.LimitIDClaudeGateway {
		return nil
	}
	return limits.PastGatewayBounds(r.g, first, now)
}

func (r gatewayReadings) FillPastSpend(l limits.SpendLimit, spend func(from, to time.Time) (float64, error)) (limits.SpendLimit, error) {
	err := l.FillPast(spend)
	return l, err
}

func gwSample(p spendwire.SpendPeriod, reset, recv time.Time, used float64) spendlimit.Sample {
	return spendlimit.Sample{Used: used, Limit: 100, Symbol: "$", Period: p, ResetsAt: reset.Unix(), ReceivedAt: recv.Unix()}
}

func gwStored(s spendlimit.Sample) *spendwire.SpendLimit {
	return &spendwire.SpendLimit{Used: s.Used, Limit: s.Limit, Symbol: s.Symbol, Period: s.Period, ResetsAt: s.ResetsAt, ReceivedAt: s.ReceivedAt}
}

type gwRecord struct {
	harness, group string
	at             time.Time
	dollars        float64
}

func gatewayRig(t *testing.T, g limits.Gateway, records ...gwRecord) *Stats {
	t.Helper()
	dir := t.TempDir()
	st, err := spendstore.Open(filepath.Join(dir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range records {
		rec := spendstore.Record{ID: "r" + strconv.Itoa(i), Harness: r.harness, Day: r.at.Local().Format(time.DateOnly), At: r.at, Group: r.group, Dollars: r.dollars}
		if err := st.Upsert(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return &Stats{Readings: gatewayReadings{g}, StateDir: dir}
}

func gwWindow(t *testing.T, s *Stats, group string, steps []string, now time.Time) statsspend.Window {
	t.Helper()
	out, err := s.buildSpend(newSpendView("", group, ""), steps, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range out.Windows {
		if w.LimitID == wire.LimitIDClaudeGateway {
			return w
		}
	}
	t.Fatalf("no gateway window in %+v", out.Windows)
	return statsspend.Window{}
}

func utc(m time.Month, d, h int) time.Time { return time.Date(2026, m, d, h, 0, 0, 0, time.UTC) }

func TestSpendRead_GatewayCoverageStartsOnTheLocalDay(t *testing.T) {
	for _, c := range []struct {
		name  string
		hours int // the zone's offset from UTC
		reset time.Time
		first string
	}{
		{"east of UTC", 2, utc(3, 12, 22), "2026-03-06"},
		{"west of UTC", -5, utc(3, 12, 3), "2026-03-04"},
	} {
		t.Run(c.name, func(t *testing.T) {
			now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.FixedZone("zone", c.hours*60*60))
			g := limits.Gateway{Limit: gwStored(gwSample(spendwire.SpendPeriodWeekly, c.reset, utc(3, 10, 9), 30))}
			out, err := gatewayRig(t, g).buildSpend(newSpendView("", "", ""), nil, now)
			if err != nil || len(out.Coverage) == 0 || out.Coverage[0].Day != c.first {
				t.Errorf("buildSpend(%v) coverage = %+v (err %v), want it to start on %s", now, out.Coverage, err, c.first)
			}
		})
	}
}

func TestSpendRead_GatewayBarSizeFollowsThePeriod(t *testing.T) {
	now := utc(3, 10, 12)
	for _, c := range []struct {
		period spendwire.SpendPeriod
		reset  time.Time
		bar    int
	}{
		{spendwire.SpendPeriodDaily, utc(3, 11, 3), 15},
		{spendwire.SpendPeriodWeekly, utc(3, 14, 3), 60},
		{spendwire.SpendPeriodMonthly, utc(3, 31, 3), 1440},
	} {
		t.Run(string(c.period), func(t *testing.T) {
			g := limits.Gateway{Limit: gwStored(gwSample(c.period, c.reset, utc(3, 10, 11), 30))}
			w := gwWindow(t, gatewayRig(t, g), "", nil, now)
			if w.BarMinutes != c.bar || w.Gateway == nil || !w.End.Equal(c.reset) || !w.Open || !w.Now || w.Gateway.Used != 30 || w.Gateway.Limit != 100 || w.Gateway.Symbol != "$" || w.Gateway.Period != string(c.period) {
				t.Fatalf("got %+v", w)
			}
		})
	}
}

func TestSpendRead_GatewayMonthlyBarsAreLocalCalendarDaysInADSTMonth(t *testing.T) {
	ny := inZone(t, "America/New_York")
	// Past period: Feb 1 to Mar 1 UTC; the current one ends Apr 1 UTC.
	prev := gwSample(spendwire.SpendPeriodMonthly, utc(3, 1, 0), utc(2, 20, 0), 20)
	cur := gwSample(spendwire.SpendPeriodMonthly, utc(4, 1, 0), utc(3, 20, 0), 50)
	g := limits.Gateway{Limit: gwStored(cur), Samples: []spendlimit.Sample{prev, cur}}
	s := gatewayRig(t, g,
		gwRecord{spendstore.HarnessClaude, "Design", utc(2, 1, 0).Add(-time.Second), 1}, // before Start
		gwRecord{spendstore.HarnessClaude, "Design", utc(2, 1, 0), 2},                   // at Start
		gwRecord{spendstore.HarnessClaude, "Queue", utc(2, 15, 12), 4},                  // inside
		gwRecord{spendstore.HarnessClaude, "Queue", utc(3, 1, 0), 8},                    // at End: not counted
		gwRecord{spendstore.HarnessCodex, "Queue", utc(2, 15, 12), 16},                  // Codex: not counted
	)
	now := time.Date(2026, 3, 20, 12, 0, 0, 0, ny)
	w := gwWindow(t, s, "", []string{wire.LimitIDClaudeGateway + "@" + strconv.FormatInt(utc(2, 1, 0).Unix(), 10)}, now)
	if w.Now || w.NextStart != utc(3, 1, 0).Unix() {
		t.Fatalf("past window: now=%v next=%d", w.Now, w.NextStart)
	}
	// Local Jan 31 19:00 EST to Feb 28 19:00 EST: 29 calendar days.
	if len(w.Bars) != 29 || w.BarMinutes != 1440 {
		t.Fatalf("want 29 daily bars, got %d (%d min)", len(w.Bars), w.BarMinutes)
	}
	for _, b := range w.Bars {
		if h, m, _ := b.At.In(ny).Clock(); h != 0 || m != 0 {
			t.Fatalf("bar %v is not a local midnight", b.At)
		}
	}
	if !w.Bars[0].Partial || !w.Bars[28].Partial || w.Bars[1].Partial {
		t.Errorf("first and last bars are partial, the rest are not: %v %v %v", w.Bars[0].Partial, w.Bars[28].Partial, w.Bars[1].Partial)
	}
	if w.Total != 6 || barSum(w) != 6 || w.Bars[0].Dollars != 2 {
		t.Errorf("total %v, bars %v, first bar %v; want 6, 6, 2", w.Total, barSum(w), w.Bars[0].Dollars)
	}

	filtered := gwWindow(t, s, "Queue", []string{wire.LimitIDClaudeGateway + "@" + strconv.FormatInt(utc(2, 1, 0).Unix(), 10)}, now)
	if filtered.Total != 4 || len(filtered.Bars) != 29 || len(filtered.Segments) != len(w.Segments) || filtered.Percent != w.Percent {
		t.Errorf("group filter changes bars only: %+v", filtered)
	}
}

func TestSpendRead_GatewayUnknownStepIsAStepError(t *testing.T) {
	g := limits.Gateway{Limit: gwStored(gwSample(spendwire.SpendPeriodWeekly, utc(3, 14, 3), utc(3, 10, 11), 30))}
	_, err := gatewayRig(t, g).buildSpend(newSpendView("", "", ""), []string{wire.LimitIDClaudeGateway + "@12345"}, utc(3, 10, 12))
	if _, ok := errors.AsType[stepError](err); !ok {
		t.Fatalf("want a stepError, got %v", err)
	}
}

func TestSpendRead_GatewayLineAndRowLine(t *testing.T) {
	now := utc(3, 10, 12)
	out, err := gatewayRig(t, limits.Gateway{Limit: gwStored(gwSample(spendwire.SpendPeriodWeekly, utc(3, 14, 3), utc(3, 10, 11), 30))}).buildSpend(newSpendView("", "", ""), nil, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range out.Lines {
		if strings.Contains(l.Text, "No limit readings yet for Claude") {
			t.Errorf("gateway card shows, so no Claude line: %q", l.Text)
		}
	}
	if w := out.Windows[0]; len(w.Segments) != 1 || w.Percent != 30 {
		t.Errorf("line from the stored samples: %+v", w)
	}

	for name, g := range map[string]limits.Gateway{
		"no period": {Limit: gwStored(gwSample("", utc(3, 14, 3), utc(3, 10, 11), 30))},
		"no reset":  {Limit: gwStored(gwSample(spendwire.SpendPeriodWeekly, time.Unix(0, 0), utc(3, 10, 11), 30))},
	} {
		out, err := gatewayRig(t, g).buildSpend(newSpendView("", "", ""), nil, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Windows) != 0 || len(out.Lines) < 2 || out.Lines[0] != (statsspend.Line{Harness: "claude", Text: "No limit readings yet for Claude."}) || out.Lines[1].Harness != "claude" || !strings.Contains(out.Lines[1].Text, "gateway") {
			t.Errorf("%s: windows %d lines %q", name, len(out.Windows), out.Lines)
		}
	}
}

// inZone makes name the local zone until the test ends.
func inZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = old })
	return loc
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
	inZone(t, "UTC")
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
	inZone(t, "UTC")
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
	inZone(t, "UTC")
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
	inZone(t, "UTC")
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
	ny := inZone(t, "America/New_York")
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
