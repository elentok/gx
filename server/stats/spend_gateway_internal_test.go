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
			if w.BarMinutes != c.bar || !w.Gateway || !w.End.Equal(c.reset) || !w.Open || !w.Now || w.GatewayUsed != 30 || w.GatewayLimit != 100 || w.GatewaySymbol != "$" || w.GatewayPeriod != string(c.period) {
				t.Fatalf("got %+v", w)
			}
		})
	}
}

func TestSpendRead_GatewayMonthlyBarsAreLocalCalendarDaysInADSTMonth(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Local
	time.Local = ny
	t.Cleanup(func() { time.Local = old })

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
	if w.Now || w.HasNext != true || w.NextStart != utc(3, 1, 0).Unix() {
		t.Fatalf("past window: now=%v next=%v/%d", w.Now, w.HasNext, w.NextStart)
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
