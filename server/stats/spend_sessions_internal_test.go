package stats

import (
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

var sessNow = time.Date(2026, 3, 10, 15, 20, 0, 0, time.Local)

func sessAt(hm string) time.Time {
	v, err := time.ParseInLocation("2006-01-02 15:04", "2026-03-10 "+hm, time.Local)
	if err != nil {
		panic(err)
	}
	return v
}

func sessStore(t *testing.T, recs ...spendstore.Record) *Stats {
	t.Helper()
	dir := t.TempDir()
	st, err := spendstore.Open(filepath.Join(dir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range recs {
		r.ID = "r" + strconv.Itoa(i)
		if r.Harness == "" {
			r.Harness = spendstore.HarnessClaude
		}
		if r.Day == "" {
			r.Day = r.At.Format(time.DateOnly)
		}
		if err := st.Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return &Stats{Deps: Deps{StateDir: dir}}
}

// sessionsOf reads the sessions of the bar of a custom range that starts at at.
func sessionsOf(t *testing.T, s *Stats, v *spendView, from, harness string, at time.Time) (*statsspend.Sessions, statsspend.Bar) {
	t.Helper()
	out, err := s.buildSpendRange(v, from, "2026-03-10", sessNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.fillSessions(&out, v, barRequest{harness: harness, at: strconv.FormatInt(at.Unix(), 10), ranged: true}); err != nil {
		t.Fatal(err)
	}
	for _, w := range out.Windows {
		if w.Harness == map[string]string{"claude": "Claude", "codex": "Codex"}[harness] {
			for _, b := range w.Bars {
				if b.At.Equal(at) {
					return out.Sessions, b
				}
			}
		}
	}
	t.Fatalf("no bar at %v", at)
	return nil, statsspend.Bar{}
}

func rowSum(s *statsspend.Sessions) float64 {
	var sum float64
	for _, r := range s.Rows {
		sum += r.Dollars
	}
	return sum
}

func rowOf(t *testing.T, s *statsspend.Sessions, id string) statsspend.SpendSession {
	t.Helper()
	for _, r := range s.Rows {
		if r.ID == id {
			return r
		}
	}
	t.Fatalf("no row %q in %+v", id, s.Rows)
	return statsspend.SpendSession{}
}

func TestSessionsRead_OneRowPerSessionWithSubagentsAndUnknownRolledUp(t *testing.T) {
	s := sessStore(t,
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:10"), Group: "Design", Step: "implementation", Dollars: 2},
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:12"), Group: "Design", Step: "implementation", Dollars: 1}, // a subagent carries the parent's root
		spendstore.Record{Root: "bbbbbbbb-2", At: sessAt("09:05"), Group: "Merge", Step: spendstore.StepNone, Dollars: 4},
		spendstore.Record{At: sessAt("09:07"), Group: "Queue", Step: spendstore.StepNone, Dollars: 8}, // no root
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:20"), Group: "Design", Step: "implementation", Dollars: 100},
	)
	got, bar := sessionsOf(t, s, newSpendView("", "", ""), "2026-03-10", "claude", sessAt("09:00"))
	if got.Count != 3 || got.Dollars != 15 || rowSum(got) != bar.Dollars || bar.Dollars != 15 {
		t.Fatalf("want 3 rows adding up to the bar's $15, got %+v (bar %v)", got, bar.Dollars)
	}
	a := rowOf(t, got, "aaaaaaaa-1")
	if a.Dollars != 3 || a.Group != "Design" || !a.Latest.Equal(sessAt("09:12")) || a.Link != "" {
		t.Errorf("parent row = %+v, want $3 with the subagent in it", a)
	}
	if want := "Design Claude aaaaaaaa (Mar 10)"; a.Name != want {
		t.Errorf("default name = %q, want %q", a.Name, want)
	}
	if len(a.Steps) != 1 || a.Steps[0].Key != "implementation" || a.Steps[0].Label != "Implementation" || a.Steps[0].Dollars != 3 {
		t.Errorf("steps = %+v", a.Steps)
	}
	b := rowOf(t, got, "bbbbbbbb-2")
	if len(b.Steps) != 1 || b.Steps[0].Label != "Merge, no step" {
		t.Errorf("stepless part = %+v, want the label \"Merge, no step\"", b.Steps)
	}
	u := rowOf(t, got, "")
	if u.Name != "Unknown sessions" || u.Link != "" || u.Group != "Claude" || u.Dollars != 8 {
		t.Errorf("unknown row = %+v", u)
	}
}

type fixedNamer struct{}

func (fixedNamer) Names(refs []sessionRef) []sessionLabel {
	out := make([]sessionLabel, len(refs))
	for i, r := range refs {
		out[i] = sessionLabel{Name: "named " + r.ID}
	}
	return out
}

func TestSessionsRead_NamesGoThroughTheResolver(t *testing.T) {
	s := sessStore(t, spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:10"), Group: "Design", Dollars: 2})
	s.namer = fixedNamer{}
	got, _ := sessionsOf(t, s, newSpendView("", "", ""), "2026-03-10", "claude", sessAt("09:00"))
	if got.Rows[0].Name != "named aaaaaaaa-1" {
		t.Errorf("name = %q, want the resolver's", got.Rows[0].Name)
	}
}

func TestSessionsRead_FiltersApplyAndRowsAddUpToTheFilteredBar(t *testing.T) {
	s := sessStore(t,
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:10"), Group: "Design", Step: "implementation", Dollars: 2},
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:11"), Group: "Queue", Step: "merge", Dollars: 4},
		spendstore.Record{Root: "bbbbbbbb-2", At: sessAt("09:12"), Group: "Queue", Step: "merge", Dollars: 8},
	)
	for _, c := range []struct {
		name        string
		group, step string
		dollars     float64
		rows        int
	}{
		{"group", "Queue", "", 12, 2},
		{"step", "", "implementation", 2, 1},
		{"unknown group", "Nope", "", 0, 0},
		{"unknown step", "", "nope", 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, bar := sessionsOf(t, s, newSpendView("", c.group, c.step), "2026-03-10", "claude", sessAt("09:00"))
			if got.Rows == nil || len(got.Rows) != c.rows || got.Dollars != c.dollars || rowSum(got) != bar.Dollars || bar.Dollars != c.dollars {
				t.Errorf("got %+v, bar %v, want %d rows adding up to $%v", got, bar.Dollars, c.rows, c.dollars)
			}
		})
	}
}

func TestSessionsRead_DayBarOfALongRangeHoldsRecordsWithNoTime(t *testing.T) {
	s := sessStore(t,
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:10"), Group: "Design", Dollars: 2},
		spendstore.Record{Root: "bbbbbbbb-2", Day: "2026-03-10", Group: "Design", Dollars: 8}, // no time
	)
	day := time.Date(2026, 3, 10, 0, 0, 0, 0, time.Local)
	got, bar := sessionsOf(t, s, newSpendView("", "", ""), "2026-02-24", "claude", day)
	if rowSum(got) != 10 || bar.Dollars != 10 {
		t.Fatalf("rows add up to %v, bar %v, want 10", rowSum(got), bar.Dollars)
	}
	nt := rowOf(t, got, "bbbbbbbb-2")
	if !nt.Latest.IsZero() || nt.Name != "Design Claude bbbbbbbb (Mar 10)" {
		t.Errorf("no-time row = %+v, want a zero latest time and the bar's day", nt)
	}
}

func TestSessionsRead_CodexSessionsWorkTheSameWay(t *testing.T) {
	s := sessStore(t,
		spendstore.Record{Harness: spendstore.HarnessCodex, Root: "cccccccc-3", At: sessAt("09:10"), Group: "Other", Step: spendstore.StepNone, Dollars: 5},
		spendstore.Record{Root: "aaaaaaaa-1", At: sessAt("09:10"), Group: "Design", Dollars: 2},
	)
	got, bar := sessionsOf(t, s, newSpendView("", "", ""), "2026-03-10", "codex", sessAt("09:00"))
	if got.Count != 1 || rowSum(got) != bar.Dollars || bar.Dollars != 5 {
		t.Fatalf("got %+v, bar %v", got, bar.Dollars)
	}
	if r := got.Rows[0]; r.Name != "Other Codex cccccccc (Mar 10)" || r.Steps[0].Label != "Outside gx" {
		t.Errorf("codex row = %+v", r)
	}
}

func TestSessionsRead_ExactWindowCountsOnlyRecordsInsideThePeriod(t *testing.T) {
	now := utc(3, 10, 12)
	g := limits.Gateway{Limit: gwStored(gwSample(spendwire.SpendPeriodMonthly, utc(3, 31, 3), utc(3, 10, 11), 30))}
	start := utc(2, 28, 3)
	s := gatewayRig(t, g,
		gwRecord{spendstore.HarnessClaude, "A", start.Add(-time.Minute), 500}, // before the period, same day bar
		gwRecord{spendstore.HarnessClaude, "A", start.Add(time.Minute), 3},
	)
	out, err := s.buildSpend(newSpendView("", "", ""), nil, now)
	if err != nil {
		t.Fatal(err)
	}
	var w statsspend.Window
	for _, c := range out.Windows {
		if c.Gateway != nil {
			w = c
		}
	}
	first := w.Bars[0]
	req := barRequest{harness: "claude", limit: w.LimitID, at: strconv.FormatInt(first.At.Unix(), 10)}
	if err := s.fillSessions(&out, newSpendView("", "", ""), req); err != nil {
		t.Fatal(err)
	}
	if got := out.Sessions; got.Dollars != 3 || first.Dollars != 3 || got.Count != 1 {
		t.Errorf("sessions = %+v, first bar $%v, want only the $3 inside the period", got, first.Dollars)
	}
}

// fiveHourReadings serves one open non-gateway Claude 5-hour window.
type fiveHourReadings struct{ start time.Time }

func (r fiveHourReadings) SpendWindows(time.Time, func(string, time.Time, time.Time) (float64, error)) ([]limits.SpendHarness, error) {
	l := limits.SpendLimit{ID: wire.LimitIDClaude5h, Bar: 15 * time.Minute, Start: r.start, End: r.start.Add(5 * time.Hour), Open: true}
	return []limits.SpendHarness{{Name: "Claude", Key: "claude", Limits: []limits.SpendLimit{l}}}, nil
}

func (fiveHourReadings) PastSpendBounds(string, time.Time, time.Time) []limits.SpendLimit { return nil }

func (fiveHourReadings) FillPastSpend(l limits.SpendLimit, _ func(from, to time.Time) (float64, error)) (limits.SpendLimit, error) {
	return l, nil
}

func TestSessionsRead_WindowStartingMidBarClipsRowsToTheWindow(t *testing.T) {
	s := sessStore(t,
		spendstore.Record{At: sessAt("10:03"), Group: "A", Dollars: 500}, // before the window, same bar
		spendstore.Record{At: sessAt("10:10"), Group: "A", Dollars: 3},
	)
	s.Readings = fiveHourReadings{start: sessAt("10:07")}
	out, err := s.buildSpend(newSpendView("", "", ""), nil, sessNow)
	if err != nil {
		t.Fatal(err)
	}
	w := out.Windows[0]
	first := w.Bars[0]
	req := barRequest{harness: "claude", limit: w.LimitID, at: strconv.FormatInt(first.At.Unix(), 10)}
	if err := s.fillSessions(&out, newSpendView("", "", ""), req); err != nil {
		t.Fatal(err)
	}
	if first.Dollars != 3 || out.Sessions.Dollars != first.Dollars || rowSum(out.Sessions) != first.Dollars {
		t.Errorf("first bar $%v, sessions $%v, rows $%v, want all $3", first.Dollars, out.Sessions.Dollars, rowSum(out.Sessions))
	}
}
