package limits

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
)

func day(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, time.UTC) }

func gsmp(used, limit float64, symbol string, p spendwire.SpendPeriod, reset, recv time.Time) spendlimit.Sample {
	return spendlimit.Sample{Used: used, Limit: limit, Symbol: symbol, Period: p, ResetsAt: reset.Unix(), ReceivedAt: recv.Unix()}
}

func storedOf(s spendlimit.Sample) *spendwire.SpendLimit {
	return &spendwire.SpendLimit{Used: s.Used, Limit: s.Limit, Symbol: s.Symbol, Period: s.Period, ResetsAt: s.ResetsAt, ReceivedAt: s.ReceivedAt}
}

func claudeRow(t *testing.T, g Gateway, now time.Time) SpendHarness {
	t.Helper()
	hs, err := SpendWindows(fakeReadings{}, g, now, noSpend)
	if err != nil {
		t.Fatal(err)
	}
	return hs[0]
}

func TestGatewayWindows_CurrentPeriodFromStoredLimit(t *testing.T) {
	cur := gsmp(30, 100, "$", spendwire.SpendPeriodMonthly, day(2026, 3, 31, 0), day(2026, 3, 9, 0))
	row := claudeRow(t, Gateway{Limit: storedOf(cur)}, day(2026, 3, 10, 0))
	if len(row.Limits) != 1 || row.Line != "" {
		t.Fatalf("row %+v", row)
	}
	l := row.Limits[0]
	if l.ID != wire.LimitIDClaudeGateway || !l.Open || !l.Start.Equal(day(2026, 2, 28, 0)) || !l.End.Equal(day(2026, 3, 31, 0)) || l.Percent != 30 || l.Bar != limitMonthlyBar || l.Gateway == nil || l.Gateway.Used != 30 || l.Gateway.Limit != 100 {
		t.Fatalf("got %+v", l)
	}
}

func TestGatewayWindows_NoStoredLimitHasNoCardOrPast(t *testing.T) {
	old := gsmp(30, 100, "$", spendwire.SpendPeriodMonthly, day(2026, 2, 28, 0), day(2026, 2, 9, 0))
	g := Gateway{Samples: []spendlimit.Sample{old}}
	if row := claudeRow(t, g, day(2026, 3, 10, 0)); len(row.Limits) != 0 || row.Line != "No limit readings yet for Claude." {
		t.Fatalf("row %+v", row)
	}
	if ws := PastGatewayBounds(g, time.Time{}, day(2026, 3, 10, 0)); len(ws) != 0 {
		t.Fatalf("past %+v", ws)
	}
}

func TestGatewayWindows_NoPeriodOrNoResetGivesReasonLine(t *testing.T) {
	for _, s := range []spendlimit.Sample{
		gsmp(30, 100, "$", "", day(2026, 3, 31, 0), day(2026, 3, 9, 0)),
		gsmp(30, 100, "$", spendwire.SpendPeriodMonthly, time.Unix(0, 0), day(2026, 3, 9, 0)),
	} {
		row := claudeRow(t, Gateway{Limit: storedOf(s)}, day(2026, 3, 10, 0))
		if len(row.Limits) != 0 || row.Line != "No limit readings yet for Claude." || !strings.Contains(row.Reason, "gateway") {
			t.Fatalf("row %+v", row)
		}
		weekly := fakeReadings{wire.LimitIDClaudeWeekly: {smp(wire.LimitIDClaudeWeekly, 10, day(2026, 3, 14, 0), day(2026, 3, 9, 0))}}
		hs, err := SpendWindows(weekly, Gateway{Limit: storedOf(s)}, day(2026, 3, 10, 0), noSpend)
		if err != nil {
			t.Fatal(err)
		}
		if len(hs[0].Limits) != 1 || !strings.Contains(hs[0].Line, "no 5-hour limit") || !strings.Contains(hs[0].Reason, "gateway") {
			t.Fatalf("weekly row %+v", hs[0])
		}
	}
}

func TestGatewayWindows_ResetPassedIsNotOpenButPastStays(t *testing.T) {
	prev := gsmp(30, 100, "$", spendwire.SpendPeriodMonthly, day(2026, 2, 28, 0), day(2026, 2, 20, 0))
	cur := gsmp(50, 100, "$", spendwire.SpendPeriodMonthly, day(2026, 3, 31, 0), day(2026, 3, 9, 0))
	g := Gateway{Limit: storedOf(cur), Samples: []spendlimit.Sample{prev, cur}}
	now := day(2026, 4, 2, 0)
	row := claudeRow(t, g, now)
	if len(row.Limits) != 1 || row.Limits[0].Open {
		t.Fatalf("row %+v", row)
	}
	ws := PastGatewayBounds(g, time.Time{}, now)
	if len(ws) != 2 || !ws[0].End.Equal(day(2026, 3, 31, 0)) || !ws[1].End.Equal(day(2026, 2, 28, 0)) {
		t.Fatalf("past %+v", ws)
	}
}

func TestGatewayPast_PercentOfNewestLimitAndWalkClampsOnce(t *testing.T) {
	m := spendwire.SpendPeriodMonthly
	reset := day(2026, 3, 31, 0)
	cur := gsmp(0, 100, "$", m, day(2026, 5, 1, 0), day(2026, 4, 1, 0))
	g := Gateway{Limit: storedOf(cur), Samples: []spendlimit.Sample{
		gsmp(99, 100, "€", m, reset, day(2026, 3, 2, 0)),           // other symbol: dropped
		gsmp(90, 100, "$", "", reset, day(2026, 3, 3, 0)),          // no period: dropped
		gsmp(80, 100, "$", m, time.Unix(0, 0), day(2026, 3, 4, 0)), // no reset: dropped
		gsmp(10, 100, "$", m, reset, day(2026, 3, 5, 0)),
		gsmp(40, 100, "$", m, reset, day(2026, 3, 20, 0)),
		gsmp(20, 100, "$", m, reset, day(2026, 3, 25, 0)), // used drop: no new period
		gsmp(60, 200, "$", m, reset, day(2026, 3, 30, 0)), // the limit rose later
		cur,
	}}
	now := day(2026, 4, 10, 0)
	ws := PastGatewayBounds(g, day(2025, 12, 15, 0), now)

	var starts []time.Time
	for _, w := range ws {
		starts = append(starts, w.Start)
	}
	want := []time.Time{day(2026, 2, 28, 0), day(2026, 1, 31, 0), day(2025, 12, 31, 0), day(2025, 11, 30, 0)}
	if !slices.EqualFunc(starts, want, time.Time.Equal) {
		t.Fatalf("starts %v, want %v", starts, want)
	}
	if ws[0].NoReading || ws[0].Percent != 30 || !ws[0].End.Equal(reset) {
		t.Fatalf("real period %+v", ws[0])
	}
	for _, w := range ws[1:] {
		if !w.NoReading || w.Open || len(w.readings) != 0 {
			t.Fatalf("no-reading period %+v", w)
		}
	}

	if err := ws[0].FillPast(func(_, _ time.Time) (float64, error) { return 0, nil }); err != nil {
		t.Fatal(err)
	}
	var pct []float64
	for _, s := range ws[0].Segments {
		for _, p := range s.Points {
			pct = append(pct, p.Percent)
		}
	}
	if !slices.Equal(pct, []float64{5, 20, 10, 30}) || len(ws[0].ResetEarly) != 1 || !ws[0].ResetEarly[0].Equal(day(2026, 3, 25, 0)) {
		t.Fatalf("points %v, reset early %v", pct, ws[0].ResetEarly)
	}
}

func TestNewGatewayReadings_LateOldSampleStaysInItsPeriod(t *testing.T) {
	p := spendwire.SpendPeriodWeekly
	oldReset, curReset := day(2026, 3, 10, 0), day(2026, 3, 17, 0)
	g := Gateway{
		Samples: []spendlimit.Sample{
			gsmp(20, 50, "$", p, oldReset, day(2026, 3, 5, 0)),
			gsmp(40, 50, "$", p, oldReset, day(2026, 3, 7, 0)),
			gsmp(3, 50, "$", p, curReset, day(2026, 3, 8, 0)),
			gsmp(45, 50, "$", p, oldReset, day(2026, 3, 9, 0)),
		},
		Limit: storedOf(gsmp(6, 50, "$", p, curReset, day(2026, 3, 10, 0))),
	}
	r := newGatewayReadings(g)
	if len(r.periods) != 2 || r.periods[0].reset != oldReset.Unix() || r.periods[1].reset != curReset.Unix() {
		t.Fatalf("periods %+v", r.periods)
	}
	var resets []int64
	for _, s := range r.samples {
		resets = append(resets, s.ResetsAt)
	}
	want := []int64{oldReset.Unix(), oldReset.Unix(), oldReset.Unix(), curReset.Unix(), curReset.Unix()}
	if !slices.Equal(resets, want) {
		t.Fatalf("sample resets %v, want %v", resets, want)
	}
}
