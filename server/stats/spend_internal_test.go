package stats

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

// fakeReadings answers a Claude 5-hour window (open), a Claude weekly window
// that has already reset (not open) and a Codex weekly window (open).
type fakeReadings struct{ now time.Time }

func (f fakeReadings) SpendWindows(_ time.Time, spend func(harness string, from, to time.Time) (float64, error)) ([]limits.SpendHarness, error) {
	card := func(harness, id string, span, bar, left time.Duration, open bool) (limits.SpendLimit, error) {
		end := f.now.Add(left)
		l := limits.SpendLimit{ID: id, Bar: bar, Start: end.Add(-span), End: end, Open: open, Percent: 10}
		if open {
			l.Segments = []limits.LimitSegment{{Points: []limits.LimitPoint{{At: l.Start.Add(time.Minute), Percent: 10}}, End: f.now}}
			l.ShowDollars = true
			d, err := spend(harness, l.Start, f.now)
			if err != nil {
				return l, err
			}
			l.Dollars = d / l.Percent
		}
		return l, nil
	}
	week := 7 * 24 * time.Hour
	c5, err := card(spendstore.HarnessClaude, wire.LimitIDClaude5h, 5*time.Hour, 15*time.Minute, 2*time.Hour, true)
	if err != nil {
		return nil, err
	}
	cw, err := card(spendstore.HarnessClaude, wire.LimitIDClaudeWeekly, week, time.Hour, -time.Hour, false)
	if err != nil {
		return nil, err
	}
	xw, err := card(spendstore.HarnessCodex, wire.LimitIDCodexWeekly, week, time.Hour, 3*24*time.Hour, true)
	if err != nil {
		return nil, err
	}
	return []limits.SpendHarness{
		{Name: "Claude", Key: spendstore.HarnessClaude, Limits: []limits.SpendLimit{c5, cw}},
		{Name: "Codex", Key: spendstore.HarnessCodex, Limits: []limits.SpendLimit{xw}},
	}, nil
}

// spendRig has records inside the 5-hour window, one only inside the weekly
// window, and one without a time.
func spendRig(t *testing.T) *Stats {
	t.Helper()
	dir := t.TempDir()
	st, err := spendstore.Open(filepath.Join(dir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	add := func(id, harness, group string, ago time.Duration, dollars float64) {
		t.Helper()
		r := spendstore.Record{ID: id, Harness: harness, Day: now.Format(time.DateOnly), Group: group, Dollars: dollars}
		if ago >= 0 {
			r.At = now.Add(-ago)
			r.Day = r.At.Format(time.DateOnly)
		}
		if err := st.Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	add("c1", spendstore.HarnessClaude, "Design", time.Hour, 1)
	add("c2", spendstore.HarnessClaude, "Other", 30*time.Minute, 2)
	add("x1", spendstore.HarnessCodex, "Other", 20*time.Minute, 4)
	add("c3", spendstore.HarnessClaude, "Queue", 10*time.Minute, 8)
	add("c4", spendstore.HarnessClaude, "Queue implement", 5*time.Minute, 16)
	add("c5", spendstore.HarnessClaude, "Design", 4*time.Hour, 32) // before the 5-hour window
	add("c6", spendstore.HarnessClaude, "Design", -1, 64)          // no time: in no bar
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return &Stats{Deps: Deps{Readings: fakeReadings{now}, StateDir: dir}}
}

func getSpend(t *testing.T, s *Stats, query string) statsspend.Spend {
	t.Helper()
	rec := httptest.NewRecorder()
	s.readSpend(rec, httptest.NewRequest(http.MethodGet, "/v1/stats/spend"+query, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var out statsspend.Spend
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func barSum(w statsspend.Window) float64 {
	var sum float64
	for _, b := range w.Bars {
		sum += b.Dollars
	}
	return sum
}

func TestSpendRead_BarsCarryPerGroupDollars(t *testing.T) {
	five := getSpend(t, spendRig(t), "").Windows[0]
	got := map[string]float64{}
	for _, b := range five.Bars {
		var sum float64
		for g, d := range b.Groups {
			got[g] += d
			sum += d
		}
		if sum != b.Dollars {
			t.Errorf("bar %v: group sum %v != dollars %v", b.At, sum, b.Dollars)
		}
	}
	want := map[string]float64{"Design": 1, "Other": 2, "Queue": 8, "Queue implement": 16}
	if len(got) != len(want) {
		t.Fatalf("group dollars = %v, want %v", got, want)
	}
	for g, d := range want {
		if got[g] != d {
			t.Errorf("group %s = %v, want %v", g, got[g], d)
		}
	}
}

func TestSpendRead_BoundsBarsAndTotals(t *testing.T) {
	out := getSpend(t, spendRig(t), "")
	if len(out.Windows) != 3 {
		t.Fatalf("windows = %d, want 3", len(out.Windows))
	}
	five, closed, weekly := out.Windows[0], out.Windows[1], out.Windows[2]
	if got := five.End.Sub(five.Start); got != 5*time.Hour || five.BarMinutes != 15 {
		t.Errorf("5-hour window spans %v with %d-minute bars, want 5h and 15", got, five.BarMinutes)
	}
	if want := 5*4 + 1; len(five.Bars) < 5*4 || len(five.Bars) > want {
		t.Errorf("5-hour bars = %d, want 20 or 21", len(five.Bars))
	}
	if five.Total != 27 || barSum(five) != 27 {
		t.Errorf("5-hour total %v, bar sum %v, want 27 (Claude only: the Codex record, the record before the window and the one without a time are out)", five.Total, barSum(five))
	}
	if got := weekly.End.Sub(weekly.Start); got != 7*24*time.Hour || weekly.BarMinutes != 60 || len(weekly.Bars) < 168 {
		t.Errorf("weekly window spans %v with %d-minute bars (%d)", got, weekly.BarMinutes, len(weekly.Bars))
	}
	if weekly.Total != 4 || barSum(weekly) != 4 || weekly.Dollars != 0.4 {
		t.Errorf("Codex weekly total %v, bar sum %v, per point %v, want 4, 4 and 0.4", weekly.Total, barSum(weekly), weekly.Dollars)
	}
	if five.Dollars != 2.7 {
		t.Errorf("Claude 5-hour dollars per point %v, want 2.7", five.Dollars)
	}
	if closed.Open || len(closed.Bars) != 0 || closed.Total != 0 {
		t.Errorf("a window past its reset must be not open with no bars: %+v", closed)
	}
	if closed.BarMinutes != 60 {
		t.Errorf("a window past its reset has %d-minute bars, want 60 (the page names the card by it)", closed.BarMinutes)
	}
}

// resetEarly marks the open 5-hour window as dropped 30 minutes ago.
type resetEarly struct{ fakeReadings }

func (r resetEarly) SpendWindows(now time.Time, spend func(harness string, from, to time.Time) (float64, error)) ([]limits.SpendHarness, error) {
	hs, err := r.fakeReadings.SpendWindows(now, spend)
	if err == nil {
		hs[0].Limits[0].ResetEarly = []time.Time{r.now.Add(-30 * time.Minute)}
	}
	return hs, err
}

// Story 22: a window that reset early keeps the spend from before the drop in its total.
func TestSpendRead_ResetEarlyWindowTotalHoldsPreDropSpend(t *testing.T) {
	s := spendRig(t)
	s.Readings = resetEarly{s.Readings.(fakeReadings)}
	five := getSpend(t, s, "").Windows[0]
	// c1 (1h ago) and c2 (30 min ago, at the drop) are at or before the drop; c3 and c4 are after it.
	if len(five.ResetEarly) != 1 || five.Total != 27 || barSum(five) != 27 {
		t.Errorf("reset-early marks %d, total %v, bar sum %v, want 1, 27 and 27", len(five.ResetEarly), five.Total, barSum(five))
	}
}

func TestSpendRead_GroupFilterChangesBarsOnly(t *testing.T) {
	s := spendRig(t)
	all := getSpend(t, s, "")
	if !reflect.DeepEqual(all.Groups, []string{"Design", "Other", "Queue", "Queue implement"}) {
		t.Errorf("groups = %v", all.Groups)
	}
	for group, want := range map[string]float64{"Other": 2, "Queue": 8, "Queue implement": 16, "Design": 1} {
		got := getSpend(t, s, "?group="+url.QueryEscape(group))
		if got.Group != group || got.Windows[0].Total != want || barSum(got.Windows[0]) != want {
			t.Errorf("%s: total %v, bar sum %v, want %v", group, got.Windows[0].Total, barSum(got.Windows[0]), want)
		}
		for i, w := range got.Windows {
			a := all.Windows[i]
			if !reflect.DeepEqual(w.Segments, a.Segments) || w.Dollars != a.Dollars || w.ShowDollars != a.ShowDollars {
				t.Errorf("%s: limit samples or dollars per point changed in window %d", group, i)
			}
		}
		if !reflect.DeepEqual(got.Coverage, all.Coverage) || !reflect.DeepEqual(got.Groups, all.Groups) {
			t.Errorf("%s: coverage or group list changed", group)
		}
	}
	if all.Windows[0].Dollars == 0 {
		t.Error("dollars per limit point is zero")
	}
}

func TestSpendRead_CoverageShowsPartialAndUnavailableDays(t *testing.T) {
	out := getSpend(t, spendRig(t), "")
	today := time.Now().Format(time.DateOnly)
	var got statsspend.DayCoverage
	for _, c := range out.Coverage {
		if c.Day == today {
			got = c
		}
	}
	if got.Claude != spendstore.CoveragePartial || got.Codex != spendstore.CoverageUnavailable {
		t.Errorf("today = %+v, want Claude partial (a record has no time) and Codex unavailable (no rollout)", got)
	}
}
