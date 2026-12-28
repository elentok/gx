package stats

import (
	"math"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

func costRow(day, project, group, harness string, tokens int64, dollars float64) tokenledger.Row {
	return tokenledger.Row{
		Key:     tokenledger.Key{Day: day, Project: project, Group: group, Harness: harness},
		Tokens:  tokens,
		Dollars: dollars,
	}
}

type fakeClaude []tokenledger.ClaudeDay

func (f fakeClaude) Range(from, to string) ([]tokenledger.ClaudeDay, error) { return f, nil }

func TestBuildClaudeUsage(t *testing.T) {
	win := limits.NewStatsWindow(statspage.StatsRangeMonth, time.Date(2026, 12, 12, 9, 0, 0, 0, time.Local))
	days := win.Labels()
	b := func(project, group, reason string, out int64, dollars float64) tokenledger.ClaudeBucket {
		return tokenledger.ClaudeBucket{Project: project, Group: group, Reason: reason, Output: out, Dollars: dollars}
	}
	src := fakeClaude{
		{Day: days[0], Coverage: tokenledger.CoverageObserved},
		{Day: days[1], Coverage: tokenledger.CoverageUnavailable},
		{Day: days[2], Coverage: tokenledger.CoveragePartial, Buckets: []tokenledger.ClaudeBucket{
			b("a", tokenledger.GroupQueue, "", 3, 0.1),
			b("b", tokenledger.GroupQueue, "", 4, 0.2),
			b("", tokenledger.GroupOther, "lineage", 1, 0.1),
			b("a", tokenledger.GroupOther, "lineage", 1, 0.2),
			b("a", tokenledger.GroupOther, "unknown launch", 1, 0.3),
		}},
	}
	all, err := buildClaudeUsage(src, win, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Days) != len(days) {
		t.Fatalf("%d days, want one per Stats day (%d)", len(all.Days), len(days))
	}
	if d := all.Days[0]; d.Coverage != "observed" || len(d.Groups) != 0 {
		t.Errorf("zero day = %+v, want observed and empty", d)
	}
	if d := all.Days[1]; d.Coverage != "unavailable" || len(d.Groups) != 0 {
		t.Errorf("gap day = %+v, want unavailable and empty", d)
	}
	if d := all.Days[len(days)-1]; d.Coverage != "unavailable" {
		t.Errorf("day missing from the store = %+v, want unavailable", d)
	}
	d := all.Days[2]
	if d.Coverage != "partial" || len(d.Groups) != 2 || d.Groups[0].Group != tokenledger.GroupOther || d.Groups[1].Group != tokenledger.GroupQueue {
		t.Fatalf("all-projects day = %+v", d)
	}
	other := d.Groups[0]
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if !near(other.Dollars, 0.6) || len(other.Reasons) != 2 || !near(other.Reasons[0].Dollars, 0.3) || !near(other.Reasons[1].Dollars, 0.3) ||
		!near(other.Reasons[0].Dollars+other.Reasons[1].Dollars, other.Dollars) {
		t.Errorf("Other = %+v, want one amount reconciling with its reasons", other)
	}
	a, err := buildClaudeUsage(src, win, "a")
	if err != nil {
		t.Fatal(err)
	}
	g := a.Days[2].Groups
	if len(g) != 2 || !near(g[0].Dollars, 0.5) || len(g[0].Reasons) != 2 || g[1].Dollars != 0.1 || g[1].Output != 3 {
		t.Errorf("project a = %+v, want unassigned and other projects excluded", g)
	}
}

func TestBuildClaudeUsage_ReadsTheSpendStore(t *testing.T) {
	dir := t.TempDir() // no claude-usage.json here
	st, err := spendstore.Open(filepath.Join(dir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	win := limits.NewStatsWindow(statspage.StatsRangeMonth, time.Date(2026, 12, 12, 9, 0, 0, 0, time.Local))
	days := win.Labels()
	add := func(id, day, project, group string, out int64, dollars float64) {
		t.Helper()
		err := st.Upsert(spendstore.Record{ID: id, Harness: spendstore.HarnessClaude, At: time.Now(), Day: day, Project: project, Group: group, Output: out, Dollars: dollars})
		if err != nil {
			t.Fatal(err)
		}
	}
	add("a/1", days[1], "p", tokenledger.GroupQueue, 3, 0.25)
	add("a/2", days[1], "p", tokenledger.GroupQueue, 4, 0.5)
	err = st.Upsert(spendstore.Record{ID: "a/3", Harness: spendstore.HarnessClaude, At: time.Now(), Day: days[1], Project: "p", Group: tokenledger.GroupOther, Reason: "no project file", Output: 1, Dollars: 0.125})
	if err != nil {
		t.Fatal(err)
	}
	add("a/4", days[2], "q", tokenledger.GroupQueue, 2, 1)
	if err := st.SetCoverage(spendstore.HarnessClaude, days[2], spendstore.CoveragePartial); err != nil {
		t.Fatal(err)
	}
	st.Close()

	sp, err := readSpend(dir, win)
	if err != nil {
		t.Fatal(err)
	}
	u, err := sp.claudeUsage(win, "")
	if err != nil {
		t.Fatal(err)
	}
	if d := u.Days[1]; d.Coverage != "observed" || len(d.Groups) != 2 || d.Groups[0].Group != tokenledger.GroupOther ||
		d.Groups[0].Dollars != 0.125 || d.Groups[1].Dollars != 0.75 || d.Groups[1].Output != 7 {
		t.Errorf("day with records = %+v", d)
	}
	if r := u.Days[1].Groups[0].Reasons; len(r) != 1 || r[0].Reason != "no project file" || r[0].Dollars != 0.125 {
		t.Errorf("Other reasons = %+v", r)
	}
	if d := u.Days[2]; d.Coverage != "partial" || len(d.Groups) != 1 || d.Groups[0].Dollars != 1 {
		t.Errorf("partial day = %+v", d)
	}
	if d := u.Days[0]; d.Coverage != "unavailable" || len(d.Groups) != 0 {
		t.Errorf("day before the first record = %+v", d)
	}
	q, err := sp.claudeUsage(win, "q")
	if err != nil {
		t.Fatal(err)
	}
	if len(q.Days[1].Groups) != 0 || q.Days[2].Groups[0].Dollars != 1 {
		t.Errorf("project q = %+v", q.Days[1:3])
	}
}

func TestSpendRead_RefusesAWindowWithADifferentSpan(t *testing.T) {
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.Local)
	month := limits.NewStatsWindow(statspage.StatsRangeMonth, now)
	sp, err := readSpend(t.TempDir(), month)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sp.claudeUsage(limits.NewStatsWindow(7, now), ""); err == nil {
		t.Error("a window of another span was served from this read")
	}
}

func stampSeries(days ...costDay) costSeries { return costSeries(days) }

func TestStatsCostSource(t *testing.T) {
	days := []string{"d1", "d2", "d3", "d4", "d5"}
	stamped := costDay{finished: true, stamped: true, tokens: 100, spend: 1}
	unstamped := costDay{finished: true}

	tests := []struct {
		name   string
		in     costSourceInput
		source []string
		// expected Queue tokens per day; -1 means no data
		queue  []float64
		design []float64
	}{
		{
			name: "stamp only",
			in: costSourceInput{
				Days:   days,
				Design: stampSeries(stamped, costDay{}, unstamped, costDay{}, costDay{}),
				Impl:   stampSeries(costDay{}, stamped, costDay{}, unstamped, costDay{}),
			},
			source: []string{"stamp", "stamp", "stamp", "stamp", "stamp"},
			queue:  []float64{0, 100, 0, -1, 0},
			design: []float64{100, 0, -1, 0, 0},
		},
		{
			name: "rebuilt then live, empty days are zero",
			in: costSourceInput{
				Days: days,
				costLedger: costLedger{
					FirstRebuilt: "d2",
					FirstLive:    "d4",
					Rows: []tokenledger.Row{
						costRow("d2", "p", "Queue", "claude", 10, 0.1),
						costRow("d4", "p", "Queue", "claude", 40, 0.4),
					},
				},
				Impl: stampSeries(stamped, stamped, stamped, stamped, stamped),
			},
			// d1 stamp (before rebuilt), d2-d3 rebuilt (d3 empty = zero), d4-d5 live
			source: []string{"stamp", "rebuilt", "rebuilt", "live", "live"},
			queue:  []float64{100, 10, 0, 40, 0},
			design: []float64{0, 0, 0, 0, 0},
		},
		{
			name: "live only: days before it fall back to stamps",
			in: costSourceInput{
				Days: days,
				costLedger: costLedger{
					FirstLive: "d3",
					Rows:      []tokenledger.Row{costRow("d3", "p", "Design", "claude", 7, 0.07)},
				},
				Design: stampSeries(unstamped, costDay{}, costDay{}, costDay{}, costDay{}),
			},
			source: []string{"stamp", "stamp", "live", "live", "live"},
			queue:  []float64{0, 0, 0, 0, 0},
			design: []float64{-1, 0, 7, 0, 0},
		},
		{
			name: "rebuilt with no live day runs to the end",
			in: costSourceInput{
				Days:       days,
				costLedger: costLedger{FirstRebuilt: "d4"},
			},
			source: []string{"stamp", "stamp", "stamp", "rebuilt", "rebuilt"},
			queue:  []float64{0, 0, 0, 0, 0},
			design: []float64{0, 0, 0, 0, 0},
		},
		{
			name: "live wins when first rebuilt day is after first live day",
			in: costSourceInput{
				Days:       days,
				costLedger: costLedger{FirstRebuilt: "d5", FirstLive: "d2"},
			},
			source: []string{"stamp", "live", "live", "live", "live"},
			queue:  []float64{0, 0, 0, 0, 0},
			design: []float64{0, 0, 0, 0, 0},
		},
		{
			name: "stamp rows are ignored on stamp days",
			in: costSourceInput{
				Days: days,
				costLedger: costLedger{
					FirstLive: "d5",
					Rows:      []tokenledger.Row{costRow("d1", "p", "Queue", "claude", 999, 9)},
				},
				Impl: stampSeries(stamped),
			},
			source: []string{"stamp", "stamp", "stamp", "stamp", "live"},
			queue:  []float64{100, 0, 0, 0, 0},
			design: []float64{0, 0, 0, 0, 0},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Pad series so every case has one entry per day.
			for len(tc.in.Design) < len(days) {
				tc.in.Design = append(tc.in.Design, costDay{})
			}
			for len(tc.in.Impl) < len(days) {
				tc.in.Impl = append(tc.in.Impl, costDay{})
			}
			got := pickCostSource(tc.in)
			if len(got) != len(days) {
				t.Fatalf("got %d days, want %d", len(got), len(days))
			}
			for i, d := range got {
				if d.Source != tc.source[i] {
					t.Errorf("day %d source = %q, want %q", i, d.Source, tc.source[i])
				}
				for name, want := range map[string]float64{"Queue": tc.queue[i], "Design": tc.design[i]} {
					a := d.Groups[name].Tokens
					if want < 0 {
						if !a.NoData {
							t.Errorf("day %d %s: want no-data, got %v", i, name, a)
						}
						continue
					}
					if a.NoData || a.Value != want {
						t.Errorf("day %d %s tokens = %+v, want %v", i, name, a, want)
					}
				}
			}
		})
	}
}

func TestStatsCostSourceHarnessSplitAndTotals(t *testing.T) {
	got := pickCostSource(costSourceInput{
		Days: []string{"d1"},
		costLedger: costLedger{
			FirstLive: "d1",
			Rows: []tokenledger.Row{
				costRow("d1", "p", "Queue", "claude", 10, 1.5),
				costRow("d1", "p", "Queue", "codex", 5, 0),
				costRow("d1", "q", "Queue", "claude", 20, 2),
			},
		},
		Design: costSeries{{}},
		Impl:   costSeries{{}},
	})
	q := got[0].Groups["Queue"]
	if q.Tokens.Value != 35 || q.Dollars.Value != 3.5 {
		t.Errorf("queue totals = %v / %v, want 35 / 3.5", q.Tokens.Value, q.Dollars.Value)
	}
	if h := q.Harness["codex"]; h.Tokens != 5 || h.Dollars != 0 {
		t.Errorf("codex = %+v, want 5 tokens $0", h)
	}
	if h := q.Harness["claude"]; h.Tokens != 30 || h.Dollars != 3.5 {
		t.Errorf("claude = %+v, want 30 tokens $3.5", h)
	}
	if q.Tokens.NoData {
		t.Error("a Codex-bearing day must not be no-data")
	}
}

func TestStatsCostSourceTriageGroup(t *testing.T) {
	got := pickCostSource(costSourceInput{
		Days: []string{"d1"},
		costLedger: costLedger{
			FirstLive: "d1",
			Rows:      []tokenledger.Row{costRow("d1", "p", tokenledger.GroupTriage, "claude", 12, 1)},
		},
		Design: costSeries{{}},
		Impl:   costSeries{{}},
	})
	if g := got[0].Groups[tokenledger.GroupTriage]; g.Tokens.Value != 12 {
		t.Errorf("Triage = %+v, want 12 tokens", g)
	}
	if o := got[0].Groups[tokenledger.GroupOther]; o.Tokens.Value != 0 {
		t.Errorf("Other = %+v, want Triage not folded in", o)
	}
	if want := []string{"Queue", "Design", "Triage", "Judge", "One-off", "Other"}; !slices.Equal(costGroups, want) {
		t.Errorf("costGroups = %v, want %v", costGroups, want)
	}
}

func TestStatsCostSourceProjectFilter(t *testing.T) {
	rows := []tokenledger.Row{
		costRow("d1", "p", "Queue", "claude", 10, 1),
		costRow("d1", "q", "Queue", "claude", 20, 2),
		costRow("d1", "", "Queue", "claude", 40, 4),
	}
	tests := []struct {
		project string
		want    float64
	}{
		{"", 70},  // All projects includes "no project"
		{"p", 10}, // a project excludes "no project" and other projects
		{"q", 20},
		{"nope", 0}, // inside the ledger range an empty day is a zero
	}
	for _, tc := range tests {
		got := pickCostSource(costSourceInput{
			Days: []string{"d1"}, costLedger: costLedger{FirstLive: "d1", Rows: rows}, Project: tc.project,
			Design: costSeries{{}}, Impl: costSeries{{}},
		})
		a := got[0].Groups["Queue"].Tokens
		if a.NoData || a.Value != tc.want {
			t.Errorf("project %q: tokens = %+v, want %v", tc.project, a, tc.want)
		}
	}
}
