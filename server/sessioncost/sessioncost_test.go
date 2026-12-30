package sessioncost_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

// The servertest harness runs this test binary as its session holder;
// without the call the binary re-runs the suite in every child and forks
// without end.
func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}

// day is the local day n days before today.
func day(n int) string { return time.Now().AddDate(0, 0, -n).Format(time.DateOnly) }

// rec is a record at noon of the day n days ago.
func rec(n int, harness, root, group string, dollars float64) spendstore.Record {
	y, m, d := time.Now().AddDate(0, 0, -n).Date()
	return spendstore.Record{Harness: harness, Root: root, Group: group, Day: day(n), At: time.Date(y, m, d, 12, 0, 0, 0, time.Local), Dollars: dollars}
}

func claude(n int, root, group string, dollars float64) spendstore.Record {
	return rec(n, spendstore.HarnessClaude, root, group, dollars)
}

// seeded starts a server over the records and returns its Spend read.
func seeded(t *testing.T, recs ...spendstore.Record) func(apiclient.SpendQuery) statsspend.Spend {
	t.Helper()
	h := servertest.Start(t)
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i := range recs {
		recs[i].ID = "r" + strconv.Itoa(i)
	}
	if err := st.InsertAll(recs); err != nil {
		t.Fatal(err)
	}
	if err := st.SetCoverage(spendstore.HarnessCodex, day(0), spendstore.CoverageObserved); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return func(q apiclient.SpendQuery) statsspend.Spend {
		t.Helper()
		out, err := h.Client.Reads.StatsSpend(context.Background(), q)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
}

func usd(v float64) *float64 { return &v }

// groups are the chart groups of the Claude entry.
func groups(t *testing.T, s statsspend.Spend) []statsspend.SessionCostGroup {
	t.Helper()
	if len(s.CostPerSession) != 2 || s.CostPerSession[0].Harness != "Claude" || s.CostPerSession[1].Harness != "Codex" {
		t.Fatalf("cost_per_session = %+v; want Claude then Codex", s.CostPerSession)
	}
	return s.CostPerSession[0].Groups
}

func want(t *testing.T, got, want []statsspend.SessionCostGroup) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("groups =\n%s\nwant\n%s", show(got), show(want))
	}
}

func show(groups []statsspend.SessionCostGroup) string {
	out := ""
	for _, g := range groups {
		latest := "none"
		if g.Latest != nil {
			latest = strconv.FormatFloat(*g.Latest, 'f', -1, 64)
		}
		out += fmt.Sprintf("%s %+v latest %s\n", g.Group, g.Days, latest)
	}
	return out
}

func TestSpendRead_CostPerSessionDefaultsToThe30DaysEndingToday(t *testing.T) {
	t.Parallel()
	read := seeded(t,
		claude(30, "old", "Design", 100),
		claude(29, "first", "Design", 8),
		claude(1, "a", "Design", 1),
		claude(1, "b", "Design", 2),
		claude(0, "c", "Design", 6),
		// Same session as "a": whole cost, counted on its first day.
		claude(0, "a", "Design", 3),
	)
	got := read(apiclient.SpendQuery{})
	want(t, groups(t, got), []statsspend.SessionCostGroup{{Group: "Design", Latest: usd(4), Days: []statsspend.SessionCostDay{
		{Day: day(29), Average: 8, Sessions: 1},
		{Day: day(1), Average: 3, Sessions: 2},
		{Day: day(0), Average: 6, Sessions: 1},
	}}})

	claudeDays, codexDays := got.CostPerSession[0].Days, got.CostPerSession[1].Days
	if len(claudeDays) != 30 || len(codexDays) != 30 {
		t.Fatalf("days = %d Claude, %d Codex; want 30 each", len(claudeDays), len(codexDays))
	}
	if claudeDays[0].Day != day(29) || claudeDays[29] != (statsspend.SessionCostCoverage{Day: day(0), Coverage: spendstore.CoverageObserved}) || claudeDays[5].Coverage != spendstore.CoverageUnavailable {
		t.Errorf("claude days = %+v", claudeDays)
	}
	if codexDays[29].Coverage != spendstore.CoverageObserved || codexDays[28].Coverage != spendstore.CoverageUnavailable {
		t.Errorf("codex days = %+v", codexDays)
	}
	if codex := got.CostPerSession[1].Groups; codex == nil || len(codex) != 0 {
		t.Errorf("codex groups = %#v; want an empty list", codex)
	}
}

func TestSpendRead_CostPerSessionFollowsFromAndTo(t *testing.T) {
	t.Parallel()
	read := seeded(t,
		claude(6, "before", "Design", 100),
		claude(5, "a", "Design", 2),
		claude(3, "b", "Design", 4),
		claude(1, "after", "Design", 100),
		// Spent after the range ends, still part of the session's cost.
		claude(1, "b", "Design", 5),
	)
	got := read(apiclient.SpendQuery{From: day(5), To: day(3)})
	want(t, groups(t, got), []statsspend.SessionCostGroup{{Group: "Design", Latest: usd(9), Days: []statsspend.SessionCostDay{
		{Day: day(5), Average: 2, Sessions: 1},
		{Day: day(3), Average: 9, Sessions: 1},
	}}})
	if n := len(got.CostPerSession[0].Days); n != 3 {
		t.Errorf("days = %d, want 3", n)
	}
}

func TestSpendRead_CostPerSessionLatestAverage(t *testing.T) {
	t.Parallel()
	read := seeded(t,
		claude(5, "quiet", "Queue", 3),
		claude(3, "before", "Design", 2),
		claude(2, "a", "Design", 4),
		claude(2, "b", "Design", 9),
	)
	// A one-day range still counts the day before it.
	got := read(apiclient.SpendQuery{From: day(2), To: day(2)})
	want(t, groups(t, got), []statsspend.SessionCostGroup{{Group: "Design", Latest: usd(5), Days: []statsspend.SessionCostDay{
		{Day: day(2), Average: 6.5, Sessions: 2},
	}}})

	got = read(apiclient.SpendQuery{From: day(5), To: day(0)})
	for _, g := range groups(t, got) {
		if g.Latest != nil {
			t.Errorf("%s latest = %v; want none", g.Group, *g.Latest)
		}
	}
}

func TestSpendRead_CostPerSessionFilters(t *testing.T) {
	t.Parallel()
	read := seeded(t,
		claude(0, "a", "Design", 2),
		claude(0, "a", "Queue", 4),
		rec(0, spendstore.HarnessCodex, "x", "Design", 8),
	)
	queue := statsspend.SessionCostGroup{Group: "Queue", Latest: usd(4), Days: []statsspend.SessionCostDay{{Day: day(0), Average: 4, Sessions: 1}}}
	design := statsspend.SessionCostGroup{Group: "Design", Latest: usd(2), Days: []statsspend.SessionCostDay{{Day: day(0), Average: 2, Sessions: 1}}}
	for _, base := range []apiclient.SpendQuery{{}, {From: day(1), To: day(0)}} {
		all := read(base)
		want(t, groups(t, all), []statsspend.SessionCostGroup{design, queue})
		if codex := all.CostPerSession[1].Groups; len(codex) != 1 || codex[0].Days[0].Average != 8 {
			t.Errorf("codex groups = %+v", codex)
		}

		narrowed := base
		narrowed.Group = "Queue"
		got := read(narrowed)
		want(t, groups(t, got), []statsspend.SessionCostGroup{queue})

		for _, q := range []apiclient.SpendQuery{
			{Split: statsspend.SplitStep},
			{StepKey: "nope"},
			{Steps: []string{"claude_5h@1"}},
		} {
			q.From, q.To = base.From, base.To
			if got := read(q); !reflect.DeepEqual(got.CostPerSession, all.CostPerSession) {
				t.Errorf("%+v changed the chart data: %+v", q, got.CostPerSession)
			}
		}
	}
}

func TestSpendRead_NoCostPerSessionForABarOrARangeError(t *testing.T) {
	t.Parallel()
	yesterday := claude(1, "a", "Design", 2)
	read := seeded(t, yesterday)
	bar := apiclient.SessionsBar{Harness: "claude", At: strconv.FormatInt(yesterday.At.Unix(), 10)}
	// The same range without a bar has the data, so its absence below is chosen.
	if got := read(apiclient.SpendQuery{From: day(2), To: day(1)}); got.CostPerSession == nil {
		t.Fatal("plain read has no cost_per_session")
	}
	for name, q := range map[string]apiclient.SpendQuery{
		"sessions_at": {From: day(2), To: day(1), Bar: bar},
		"range error": {From: day(0), To: day(1)},
		"from alone":  {From: day(1)},
	} {
		if got := read(q); got.CostPerSession != nil {
			t.Errorf("%s: cost_per_session = %+v; want none", name, got.CostPerSession)
		}
	}
}
