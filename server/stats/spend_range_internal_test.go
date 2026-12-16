package stats

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

// rangeRig is a store with fixed records and a fixed clock (2026-03-10 15:20
// local): Claude has records on 03-09 and 03-10 and one with no time on 03-10;
// Codex has one record and coverage on 03-10 only.
func rangeRig(t *testing.T) (*Stats, time.Time) {
	t.Helper()
	dir := t.TempDir()
	st, err := spendstore.Open(filepath.Join(dir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 10, 15, 20, 0, 0, time.Local)
	at := func(day, hm string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", day+" "+hm, time.Local)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, r := range []spendstore.Record{
		{ID: "a", Harness: spendstore.HarnessClaude, Day: "2026-03-09", At: at("2026-03-09", "10:05"), Group: "Design", Dollars: 1},
		{ID: "b", Harness: spendstore.HarnessClaude, Day: "2026-03-10", At: at("2026-03-10", "09:10"), Group: "Queue", Dollars: 2},
		{ID: "c", Harness: spendstore.HarnessClaude, Day: "2026-03-10", At: at("2026-03-10", "15:10"), Group: "Design", Dollars: 4},
		{ID: "d", Harness: spendstore.HarnessClaude, Day: "2026-03-10", Group: "Design", Dollars: 8}, // no time
		{ID: "e", Harness: spendstore.HarnessCodex, Day: "2026-03-10", At: at("2026-03-10", "09:30"), Group: "Other", Dollars: 16},
	} {
		if err := st.Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.SetCoverage(spendstore.HarnessCodex, "2026-03-10", spendstore.CoverageObserved); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	// Readings stay nil: a range works with no limits.
	return &Stats{Deps: Deps{StateDir: dir}}, now
}

func rangeRead(t *testing.T, group, from, to string) statsspend.Spend {
	t.Helper()
	s, now := rangeRig(t)
	out, err := s.buildSpendRange(newSpendView("", group, ""), from, to, now)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSpendRange_BarSizeFollowsTheDateCount(t *testing.T) {
	for _, c := range []struct {
		from, to string
		minutes  int
	}{
		{"2026-03-10", "2026-03-10", 15}, {"2026-03-09", "2026-03-10", 60},
		{"2026-02-25", "2026-03-10", 60}, {"2026-02-24", "2026-03-10", 1440}, {"2025-12-11", "2026-03-10", 1440},
	} {
		out := rangeRead(t, "", c.from, c.to)
		if out.Error != "" || len(out.Windows) != 2 || out.Windows[0].BarMinutes != c.minutes || out.Windows[1].BarMinutes != c.minutes {
			t.Errorf("%s..%s: want two windows of %d-minute bars, got %+v", c.from, c.to, c.minutes, out)
		}
	}
}

func TestSpendRange_ErrorsShowInlineWithNoChart(t *testing.T) {
	for _, c := range []struct{ name, from, to string }{
		{"91 dates", "2025-12-10", "2026-03-10"},
		{"to before from", "2026-03-10", "2026-03-09"},
		{"to after today", "2026-03-09", "2026-03-11"},
	} {
		out := rangeRead(t, "", c.from, c.to)
		if out.Error == "" || len(out.Windows) != 0 {
			t.Errorf("%s: want an error and no windows, got %+v", c.name, out)
		}
	}
}

func TestSpendRange_EndingTodayHasNowAndAPartialLastBar(t *testing.T) {
	w := rangeRead(t, "", "2026-03-10", "2026-03-10").Windows[0]
	last := w.Bars[len(w.Bars)-1]
	if !w.Now || !last.Partial || last.At.Hour() != 15 || last.At.Minute() != 15 {
		t.Errorf("want Now and a partial 15:15 last bar, got now=%v last=%+v", w.Now, last)
	}
	if past := rangeRead(t, "", "2026-03-09", "2026-03-09").Windows[0]; past.Now || past.Bars[len(past.Bars)-1].Partial {
		t.Errorf("a range that ends before today has no Now marker: %+v", past)
	}
}

func TestSpendRange_NoTimeRecordIsInTheDailyBarOnly(t *testing.T) {
	hourly := rangeRead(t, "", "2026-03-09", "2026-03-10").Windows[0]
	if hourly.Total != 7 || barSum(hourly) != 7 {
		t.Errorf("hourly total = %v, bars = %v, want 7 (the no-time $8 is in no bar)", hourly.Total, barSum(hourly))
	}
	daily := rangeRead(t, "", "2026-02-24", "2026-03-10").Windows[0]
	if daily.Total != 15 || barSum(daily) != 15 {
		t.Errorf("daily total = %v, want 15 with the no-time record", daily.Total)
	}
	last := daily.Bars[len(daily.Bars)-1]
	if last.Groups["Design"] != 12 || last.Groups["Queue"] != 2 {
		t.Errorf("last daily bar groups = %v", last.Groups)
	}
	var day statsspend.DayCoverage
	for _, c := range rangeRead(t, "", "2026-03-09", "2026-03-10").Coverage {
		if c.Day == "2026-03-10" {
			day = c
		}
	}
	if day.Claude != spendstore.CoveragePartial {
		t.Errorf("the no-time record's day = %q for Claude, want partial", day.Claude)
	}
}

func TestSpendRange_GapsReadAtLeastAndEmptyHarnessSaysSo(t *testing.T) {
	out := rangeRead(t, "", "2026-03-09", "2026-03-10")
	claude, codex := out.Windows[0], out.Windows[1]
	if !claude.AtLeast || claude.GapLine == "" {
		t.Errorf("Claude has a partial day: want at-least and a gap line, got %+v", claude)
	}
	if !codex.AtLeast || codex.GapLine == "" {
		t.Errorf("Codex has no coverage before 03-10: want at-least and a gap line, got %+v", codex)
	}
	if claude.Empty != "" {
		t.Errorf("Claude has spend: %q", claude.Empty)
	}
	none := rangeRead(t, "", "2026-03-01", "2026-03-02")
	if none.Windows[0].Empty != "No Claude spend in this range" || none.Windows[1].Empty != "No Codex spend in this range" {
		t.Errorf("empty messages: %q, %q", none.Windows[0].Empty, none.Windows[1].Empty)
	}
}

func TestSpendRange_GroupHidingSpendIsNotNoSpend(t *testing.T) {
	out := rangeRead(t, "Chat", "2026-03-09", "2026-03-10")
	for i, want := range []string{"No Chat spend for Claude in this range", "No Chat spend for Codex in this range"} {
		if got := out.Windows[i].Empty; got != want {
			t.Errorf("window %d Empty = %q, want %q", i, got, want)
		}
	}
}

func TestSpendRange_GroupFilterKeepsTheRangeParams(t *testing.T) {
	out := rangeRead(t, "Queue", "2026-03-09", "2026-03-10")
	if out.Windows[0].Total != 2 || out.Group != "Queue" || len(out.Groups) != 3 {
		t.Errorf("group filter: total %v, group %q, groups %v", out.Windows[0].Total, out.Group, out.Groups)
	}
}
