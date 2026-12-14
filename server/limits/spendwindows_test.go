package limits

import (
	"errors"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
)

func TestSpendWindows(t *testing.T) {
	utc := time.UTC
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tzdata:", err)
	}
	at := func(loc *time.Location, y int, m time.Month, d, h, min int) time.Time {
		return time.Date(y, m, d, h, min, 0, 0, loc)
	}

	cases := []struct {
		name string
		now  time.Time
		days map[string]float64
		want spendWindows
	}{
		{
			name: "mid-week, ledger covers everything",
			now:  at(utc, 2026, 10, 14, 12, 0), // Wednesday
			days: map[string]float64{
				"2026-10-01": 1, "2026-10-10": 2, "2026-10-11": 4, "2026-10-13": 8, "2026-10-14": 16,
			},
			want: spendWindows{
				First: "2026-10-01",
				Today: spendWindow{Total: 16},
				Week:  spendWindow{Total: 4 + 8 + 16},
				Month: spendWindow{Total: 31},
			},
		},
		{
			name: "today is Sunday: week starts today",
			now:  at(utc, 2026, 10, 11, 9, 0),
			days: map[string]float64{"2026-10-10": 2, "2026-10-11": 4, "2026-10-01": 1},
			want: spendWindows{First: "2026-10-01", Today: spendWindow{Total: 4}, Week: spendWindow{Total: 4}, Month: spendWindow{Total: 7}},
		},
		{
			name: "today is the 1st: month starts today",
			now:  at(utc, 2026, 10, 1, 9, 0), // Thursday
			days: map[string]float64{"2026-09-30": 2, "2026-10-01": 4, "2026-09-27": 1},
			want: spendWindows{
				First: "2026-09-27",
				Today: spendWindow{Total: 4},
				Week:  spendWindow{Total: 1 + 2 + 4}, // Sunday 09-27 through 10-01
				Month: spendWindow{Total: 4},
			},
		},
		{
			name: "week crosses a month boundary",
			now:  at(utc, 2026, 10, 2, 9, 0), // Friday, Sunday was 09-27
			days: map[string]float64{"2026-09-26": 100, "2026-09-27": 1, "2026-09-30": 2, "2026-10-01": 4, "2026-10-02": 8},
			want: spendWindows{
				First: "2026-09-26",
				Today: spendWindow{Total: 8},
				Week:  spendWindow{Total: 1 + 2 + 4 + 8},
				Month: spendWindow{Total: 4 + 8},
			},
		},
		{
			name: "week crosses a year boundary",
			now:  at(utc, 2027, 1, 2, 9, 0), // Saturday, Sunday was 2026-12-27
			days: map[string]float64{"2026-12-26": 100, "2026-12-27": 1, "2026-12-31": 2, "2027-01-01": 4, "2027-01-02": 8},
			want: spendWindows{
				First: "2026-12-26",
				Today: spendWindow{Total: 8},
				Week:  spendWindow{Total: 1 + 2 + 4 + 8},
				Month: spendWindow{Total: 4 + 8},
			},
		},
		{
			name: "ledger starts mid-window",
			now:  at(utc, 2026, 10, 14, 12, 0),
			days: map[string]float64{"2026-10-13": 8, "2026-10-14": 16},
			want: spendWindows{First: "2026-10-13", Today: spendWindow{Total: 16}, Week: spendWindow{Total: 24, Short: true}, Month: spendWindow{Total: 24, Short: true}},
		},
		{
			name: "first day equal to window start is not short",
			now:  at(utc, 2026, 10, 14, 12, 0),
			days: map[string]float64{"2026-10-11": 4, "2026-10-14": 16},
			want: spendWindows{First: "2026-10-11", Today: spendWindow{Total: 16}, Week: spendWindow{Total: 20}, Month: spendWindow{Total: 20, Short: true}},
		},
		{
			name: "ledger with gaps",
			now:  at(utc, 2026, 10, 14, 12, 0),
			days: map[string]float64{"2026-10-01": 1, "2026-10-12": 2},
			want: spendWindows{First: "2026-10-01", Today: spendWindow{}, Week: spendWindow{Total: 2}, Month: spendWindow{Total: 3}},
		},
		{
			name: "empty ledger",
			now:  at(utc, 2026, 10, 14, 12, 0),
			days: map[string]float64{},
			want: spendWindows{},
		},
		{
			name: "daylight-saving week",
			now:  at(ny, 2026, 3, 11, 12, 0), // Wednesday; clocks sprang forward Sun 03-08
			days: map[string]float64{"2026-03-07": 100, "2026-03-08": 1, "2026-03-09": 2, "2026-03-10": 4, "2026-03-11": 8},
			want: spendWindows{
				First: "2026-03-07",
				Today: spendWindow{Total: 8},
				Week:  spendWindow{Total: 1 + 2 + 4 + 8},
				Month: spendWindow{Total: 115, Short: true},
			},
		},
		{
			name: "daylight-saving fall back, Sunday of the change",
			now:  at(ny, 2026, 11, 1, 23, 30), // Sunday, clocks fell back that day
			days: map[string]float64{"2026-10-31": 100, "2026-11-01": 3},
			want: spendWindows{
				First: "2026-10-31",
				Today: spendWindow{Total: 3},
				Week:  spendWindow{Total: 3},
				Month: spendWindow{Total: 3},
			},
		},
		{
			name: "future keys are excluded",
			now:  at(utc, 2026, 10, 14, 12, 0),
			days: map[string]float64{"2026-10-14": 1, "2026-10-15": 50},
			want: spendWindows{First: "2026-10-14", Today: spendWindow{Total: 1}, Week: spendWindow{Total: 1, Short: true}, Month: spendWindow{Total: 1, Short: true}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := computeSpendWindows(tc.now, tc.days)
			if got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

type fakeReadings map[string][]wire.LimitSample

func (f fakeReadings) Samples(id string) []wire.LimitSample { return f[id] }

func (f fakeReadings) Latest(id string) (wire.LimitSample, bool) {
	s := f[id]
	if len(s) == 0 {
		return wire.LimitSample{}, false
	}
	return s[len(s)-1], true
}

var winNow = time.Unix(1_000_000, 0)

func smp(id string, pct float64, reset, recv time.Time) wire.LimitSample {
	return wire.LimitSample{LimitID: id, UsedPercentage: pct, ResetsAt: reset.Unix(), ReceivedAt: recv.Unix()}
}

func noSpend(_ string, _, _ time.Time) (float64, error) { return 0, nil }

func mustSpendWindows(t *testing.T, r limitReadings, spend spendSumFunc) []SpendHarness {
	t.Helper()
	return mustSpendWindowsWith(t, r, Gateway{}, spend)
}

func mustSpendWindowsWith(t *testing.T, r limitReadings, g Gateway, spend spendSumFunc) []SpendHarness {
	t.Helper()
	hs, err := SpendWindows(r, g, winNow, spend)
	if err != nil {
		t.Fatal(err)
	}
	return hs
}

func claude5h(t *testing.T, r fakeReadings, spend spendSumFunc) SpendLimit {
	t.Helper()
	if spend == nil {
		spend = noSpend
	}
	h := mustSpendWindows(t, r, spend)[0]
	if len(h.Limits) == 0 {
		t.Fatalf("no cards, line %q", h.Line)
	}
	return h.Limits[0]
}

func TestSpendWindows_BoundsAndOpen(t *testing.T) {
	reset := winNow.Add(2 * time.Hour)
	r := fakeReadings{wire.LimitIDClaude5h: {smp(wire.LimitIDClaude5h, 10, reset, winNow.Add(-time.Hour))}}
	l := claude5h(t, r, nil)
	if !l.Open || !l.Start.Equal(reset.Add(-5*time.Hour)) || !l.End.Equal(reset) {
		t.Fatalf("got %+v", l)
	}
	r[wire.LimitIDClaude5h] = []wire.LimitSample{smp(wire.LimitIDClaude5h, 10, winNow.Add(-time.Minute), winNow.Add(-time.Hour))}
	if claude5h(t, r, nil).Open {
		t.Fatal("past reset must not be open")
	}
}

func TestSpendWindows_HarnessLines(t *testing.T) {
	reset := winNow.Add(time.Hour)
	r := fakeReadings{wire.LimitIDClaudeWeekly: {smp(wire.LimitIDClaudeWeekly, 3, reset, winNow)}}
	hs := mustSpendWindows(t, r, noSpend)
	if hs[0].Line != "Claude has no 5-hour limit on this account, so only the weekly window shows." || len(hs[0].Limits) != 1 {
		t.Fatalf("claude: %+v", hs[0])
	}
	if hs[1].Line != "No limit readings yet for Codex." || len(hs[1].Limits) != 0 {
		t.Fatalf("codex: %+v", hs[1])
	}
}

func TestSpendWindows_LostLimitHasNoCard(t *testing.T) {
	reset := winNow.Add(time.Hour)
	r := fakeReadings{
		wire.LimitIDCodex5h:     {smp(wire.LimitIDCodex5h, 40, reset, winNow.Add(-3*time.Hour))},
		wire.LimitIDCodexWeekly: {smp(wire.LimitIDCodexWeekly, 3, reset, winNow)},
	}
	lost := lostHistory{r}
	hs := mustSpendWindows(t, lost, noSpend)
	if len(hs[1].Limits) != 1 || hs[1].Limits[0].ID != wire.LimitIDCodexWeekly ||
		hs[1].Line != "Codex has no 5-hour limit on this account, so only the weekly window shows." {
		t.Fatalf("got %+v", hs[1])
	}
}

type lostHistory struct{ fakeReadings }

func (l lostHistory) Latest(id string) (wire.LimitSample, bool) {
	if id == wire.LimitIDCodex5h {
		return wire.LimitSample{}, false
	}
	return l.fakeReadings.Latest(id)
}

func TestSpendWindows_ResetMovedStartsNewWindow(t *testing.T) {
	id := wire.LimitIDClaude5h
	old := winNow.Add(3 * time.Hour)
	moved := winNow.Add(4 * time.Hour) // more than 5 minutes later, old still ahead
	r := fakeReadings{id: {
		smp(id, 50, old, winNow.Add(-90*time.Minute)),
		smp(id, 2, moved, winNow.Add(-time.Hour)),
	}}
	l := claude5h(t, r, nil)
	if len(l.Segments) != 1 || len(l.Segments[0].Points) != 1 || len(l.ResetEarly) != 0 {
		t.Fatalf("old window must be gone: %+v", l)
	}
}

func TestSpendWindows_DropInsideOneResetIsResetEarly(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(3 * time.Hour)
	dropAt := winNow.Add(-time.Hour)
	r := fakeReadings{id: {
		smp(id, 50, reset, winNow.Add(-90*time.Minute)),
		smp(id, 5, reset, dropAt),
	}}
	l := claude5h(t, r, nil)
	if len(l.ResetEarly) != 1 || !l.ResetEarly[0].Equal(dropAt) || len(l.Segments) != 2 {
		t.Fatalf("got %+v", l)
	}
}

func TestSpendWindows_JitterIsNotAReset(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(3 * time.Hour)
	r := fakeReadings{id: {
		smp(id, 10, reset, winNow.Add(-90*time.Minute)),
		smp(id, 20, reset.Add(85*time.Second), winNow.Add(-time.Hour)),
	}}
	l := claude5h(t, r, nil)
	if len(l.Segments) != 1 || len(l.Segments[0].Points) != 2 || len(l.ResetEarly) != 0 {
		t.Fatalf("got %+v", l)
	}
}

func TestSpendWindows_UnstartedCodexNotOpen(t *testing.T) {
	id := wire.LimitIDCodexWeekly
	recv := winNow.Add(-time.Minute)
	r := fakeReadings{id: {smp(id, 0, recv.Add(7*24*time.Hour), recv)}}
	h := mustSpendWindows(t, r, noSpend)[1]
	if len(h.Limits) != 1 || h.Limits[0].Open {
		t.Fatalf("got %+v", h)
	}
}

func TestSpendWindows_FirstReadingGapMark(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(3 * time.Hour)
	for pct, want := range map[float64]bool{12: true, 5: false} {
		r := fakeReadings{id: {smp(id, pct, reset, winNow.Add(-time.Hour))}}
		if got := claude5h(t, r, nil).GapMark; got != want {
			t.Errorf("first reading %v%%: gap mark %v, want %v", pct, got, want)
		}
	}
}

func TestSpendWindows_OutageBreaksLine(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(time.Hour)
	r := fakeReadings{id: {
		smp(id, 10, reset, winNow.Add(-4*time.Hour)),
		smp(id, 20, reset, winNow.Add(-time.Hour)),
	}}
	l := claude5h(t, r, nil)
	if len(l.Outages) != 1 || len(l.Segments) != 2 || len(l.ResetEarly) != 0 {
		t.Fatalf("got %+v", l)
	}
}

func TestSpendWindows_OutageThenDropIsResetEarly(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(3 * time.Hour)
	dropAt := winNow.Add(-time.Hour)
	var from time.Time
	spend := func(_ string, f, _ time.Time) (float64, error) { from = f; return 10, nil }
	r := fakeReadings{id: {
		smp(id, 50, reset, winNow.Add(-4*time.Hour)),
		smp(id, 5, reset, dropAt),
	}}
	l := claude5h(t, r, spend)
	if len(l.Outages) != 1 || len(l.Segments) != 2 || len(l.ResetEarly) != 1 || !l.ResetEarly[0].Equal(dropAt) {
		t.Fatalf("got %+v", l)
	}
	if !from.Equal(dropAt) {
		t.Fatalf("dollars per point start at %v, want the drop %v", from, dropAt)
	}
}

func TestSpendWindows_SpendErrorIsReturned(t *testing.T) {
	id := wire.LimitIDClaude5h
	r := fakeReadings{id: {smp(id, 10, winNow.Add(time.Hour), winNow.Add(-time.Minute))}}
	boom := errors.New("boom")
	if _, err := SpendWindows(r, Gateway{}, winNow, func(string, time.Time, time.Time) (float64, error) { return 0, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestSpendWindows_DollarsPerPoint(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(3 * time.Hour)
	dropAt := winNow.Add(-time.Hour)
	var from time.Time
	spend := func(_ string, f, _ time.Time) (float64, error) { from = f; return 10, nil }

	r := fakeReadings{id: {
		smp(id, 50, reset, winNow.Add(-90*time.Minute)),
		smp(id, 5, reset, dropAt),
	}}
	l := claude5h(t, r, spend)
	if !l.ShowDollars || l.Dollars != 2 || !from.Equal(dropAt) {
		t.Fatalf("after marker: %+v from %v", l, from)
	}

	r = fakeReadings{id: {smp(id, 0, reset, winNow.Add(-time.Hour))}}
	if claude5h(t, r, spend).ShowDollars {
		t.Fatal("0% must hide dollars")
	}

	r = fakeReadings{id: {smp(id, 30, winNow.Add(-time.Minute), winNow.Add(-time.Hour))}}
	if claude5h(t, r, spend).ShowDollars {
		t.Fatal("no open window must hide dollars")
	}
}

func pastWindows(t *testing.T, id string, span time.Duration, r fakeReadings, firstSpend time.Time) []SpendLimit {
	t.Helper()
	return pastWindowsBy(t, id, spanStart(span), r, firstSpend)
}

func pastWindowsBy(t *testing.T, id string, startOf PeriodStart, r fakeReadings, firstSpend time.Time) []SpendLimit {
	t.Helper()
	ws, err := PastSpendWindows(r, id, startOf, time.Hour, firstSpend, winNow, func(_, _ time.Time) (float64, error) { return 0, nil })
	if err != nil {
		t.Fatal(err)
	}
	return ws
}

func TestPastSpendWindows_NewestFirstForBothSpans(t *testing.T) {
	for id, span := range map[string]time.Duration{wire.LimitIDClaude5h: limitFiveHourSpan, wire.LimitIDClaudeWeekly: limitWeeklySpan} {
		r1, r2 := winNow.Add(-3*span), winNow.Add(-span)
		r := fakeReadings{id: {
			smp(id, 10, r1, r1.Add(-span/2)),
			smp(id, 20, r2, r2.Add(-span/2)),
			smp(id, 30, winNow.Add(span), winNow.Add(-time.Minute)), // current window
		}}
		ws := pastWindows(t, id, span, r, time.Time{})
		if len(ws) != 2 || !ws[0].End.Equal(r2) || !ws[0].Start.Equal(r2.Add(-span)) || !ws[1].End.Equal(r1) || !ws[0].Open || ws[0].NoReading || ws[0].Percent != 20 {
			t.Fatalf("%s: got %+v", id, ws)
		}
	}
}

func TestPastSpendWindows_JitterIsOneWindow(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(-time.Hour)
	r := fakeReadings{id: {smp(id, 10, reset, reset.Add(-2*time.Hour)), smp(id, 20, reset.Add(85*time.Second), reset.Add(-time.Hour))}}
	if ws := pastWindows(t, id, limitFiveHourSpan, r, time.Time{}); len(ws) != 1 || len(ws[0].Segments[0].Points) != 2 {
		t.Fatalf("got %+v", ws)
	}
}

func TestPastSpendWindows_UnstartedAndNoResetAddNone(t *testing.T) {
	id := wire.LimitIDCodexWeekly
	recv := winNow.Add(-10 * 24 * time.Hour)
	r := fakeReadings{id: {smp(id, 0, recv.Add(7*24*time.Hour), recv), {LimitID: id, UsedPercentage: 40, ReceivedAt: recv.Unix()}}}
	if ws := pastWindows(t, id, limitWeeklySpan, r, time.Time{}); len(ws) != 0 {
		t.Fatalf("got %+v", ws)
	}
}

func TestPastSpendWindows_EarlyResetCutsWindow(t *testing.T) {
	id := wire.LimitIDClaude5h
	r1, r2 := winNow.Add(-2*time.Hour), winNow.Add(-5*time.Hour) // r1 starts at -7h, cutting r2
	r := fakeReadings{id: {smp(id, 10, r2, r2.Add(-3*time.Hour)), smp(id, 20, r1, r1.Add(-time.Hour))}}
	ws := pastWindows(t, id, limitFiveHourSpan, r, time.Time{})
	if len(ws) != 2 || !ws[1].Cut || !ws[1].End.Equal(ws[0].Start) || ws[0].Cut || !ws[1].End.Before(r2) {
		t.Fatalf("got %+v", ws)
	}
}

func TestPastSpendWindows_GapIsSkippedAndBackToBackStopsAtFirstReading(t *testing.T) {
	id := wire.LimitIDClaude5h
	span := limitFiveHourSpan
	r1, r2 := winNow.Add(-2*time.Hour), winNow.Add(-30*time.Hour)
	r := fakeReadings{id: {smp(id, 10, r2, r2.Add(-time.Hour)), smp(id, 20, r1, r1.Add(-time.Hour))}}
	first := r2.Add(-span).Add(-12 * time.Hour)
	ws := pastWindows(t, id, span, r, first)
	if len(ws) != 5 || ws[0].NoReading || ws[1].NoReading || !ws[0].Start.Equal(r1.Add(-span)) || !ws[1].End.Equal(r2) {
		t.Fatalf("gap between real windows must stay: %+v", ws)
	}
	for i := 3; i < len(ws); i++ {
		w := ws[i]
		if !w.NoReading || w.Open || w.ShowDollars || len(w.Segments) != 0 || !w.End.Equal(ws[i-1].Start) || !w.End.Add(-span).Equal(w.Start) {
			t.Fatalf("window %d: %+v", i, w)
		}
	}
	if last := ws[4]; !last.Start.Before(first) || last.End.Before(first) {
		t.Fatalf("last window does not hold the first spend day: %+v", last)
	}
}

func TestPastSpendWindows_SpendErrorIsReturned(t *testing.T) {
	id := wire.LimitIDClaude5h
	reset := winNow.Add(-time.Hour)
	r := fakeReadings{id: {smp(id, 10, reset, reset.Add(-time.Hour))}}
	if _, err := PastSpendWindows(r, id, spanStart(limitFiveHourSpan), time.Hour, time.Time{}, winNow, func(_, _ time.Time) (float64, error) { return 0, errors.New("boom") }); err == nil {
		t.Fatal("want error")
	}
}

func TestPastSpendWindows_StartRuleIsNotASpan(t *testing.T) {
	id := wire.LimitIDClaude5h
	monthBack := func(reset time.Time) time.Time { return reset.AddDate(0, -1, 0) }
	r1 := time.Date(1970, 1, 10, 0, 0, 0, 0, time.UTC) // before winNow
	first := time.Date(1969, 10, 15, 0, 0, 0, 0, time.UTC)
	r := fakeReadings{id: {smp(id, 10, r1, r1.Add(-time.Hour))}}
	ws := pastWindowsBy(t, id, monthBack, r, first)
	end := r1
	if len(ws) != 3 {
		t.Fatalf("got %d windows: %+v", len(ws), ws)
	}
	for i, w := range ws {
		if !w.End.Equal(end) || !w.Start.Equal(monthBack(end)) || w.NoReading != (i > 0) {
			t.Fatalf("window %d: %+v, want end %v", i, w, end)
		}
		end = monthBack(end)
	}
}
