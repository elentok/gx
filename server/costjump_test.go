package server_test

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

const (
	costToday     = 0
	costYesterday = 1
	costOlder     = 4
	costFile      = "cost-warnings.json"
)

// costTime is noon of the local day n days before today: a check time.
func costTime(n int) time.Time {
	y, m, d := time.Now().AddDate(0, 0, -n).Date()
	return time.Date(y, m, d, 12, 0, 0, 0, time.Local)
}

func costDay(n int) string { return costTime(n).Format(time.DateOnly) }

type costSeed struct {
	harness, group string
	// ago is the start day, in days before today.
	ago   int
	costs []float64
}

func claudeCost(group string, ago int, costs ...float64) costSeed {
	return costSeed{spendstore.HarnessClaude, group, ago, costs}
}

func flat(n int, v float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = v
	}
	return out
}

// jumped is a group whose sessions cost base before and recent today.
func jumped(group string, base, recent float64) []costSeed {
	return []costSeed{claudeCost(group, costOlder, flat(5, base)...), claudeCost(group, costToday, flat(5, recent)...)}
}

// seedCosts writes one session per cost into the spend store of h.
func seedCosts(t *testing.T, h *servertest.Harness, seeds ...costSeed) {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	var recs []spendstore.Record
	for i, s := range seeds {
		for j, c := range s.costs {
			id := strconv.Itoa(i) + "-" + strconv.Itoa(j)
			recs = append(recs, spendstore.Record{ID: id, Harness: s.harness, Root: id, Group: s.group, Day: costDay(s.ago), At: costTime(s.ago), Dollars: c})
		}
	}
	if err := st.InsertAll(recs); err != nil {
		t.Fatal(err)
	}
}

// startCosts is a server whose own hourly check does not run, so only the test's
// calls write warnings.
func startCosts(t *testing.T, seeds ...costSeed) *servertest.Harness {
	t.Helper()
	h := servertest.Start(t, func(c *server.Config) { c.TokenPollInterval = time.Hour })
	seedCosts(t, h, seeds...)
	return h
}

func checkAt(t *testing.T, h *servertest.Harness, ago int) {
	t.Helper()
	if err := server.SessionCostOf(h.Server).CheckAt(costTime(ago)); err != nil {
		t.Fatal(err)
	}
}

func costRead(t *testing.T, h *servertest.Harness, q apiclient.SpendQuery) statsspend.Spend {
	t.Helper()
	out, err := h.Client.Reads.StatsSpend(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// warned lists the warnings of a Spend read as "Harness/group day recent base".
func warned(s statsspend.Spend) []string {
	out := []string{}
	for _, h := range s.CostPerSession {
		for _, g := range h.Groups {
			for _, w := range g.Warnings {
				out = append(out, h.Harness+"/"+g.Group+" "+w.Day+" "+
					strconv.FormatFloat(w.RecentMean, 'f', -1, 64)+" "+strconv.FormatFloat(w.BaseMean, 'f', -1, 64))
			}
		}
	}
	return out
}

func wantWarned(t *testing.T, h *servertest.Harness, want ...string) {
	t.Helper()
	got := warned(costRead(t, h, apiclient.SpendQuery{}))
	if !reflect.DeepEqual(got, append([]string{}, want...)) {
		t.Errorf("warnings = %q, want %q", got, want)
	}
}

func TestCostJump_Rule(t *testing.T) {
	t.Parallel()
	spread := []float64{0, 0, 0, 20, 30} // mean 10, population stdev ~12.6
	h := startCosts(t, slicesOf(
		jumped("Exact", 2, 3),
		jumped("Under", 2, 2.99),
		[]costSeed{claudeCost("Noisy", costOlder, spread...), claudeCost("Noisy", costToday, flat(5, 16)...)},
		// The standard error bar is 32.6 here; a sample stdev would put it at 35.3.
		[]costSeed{claudeCost("Population", costOlder, spread...), claudeCost("Population", costToday, flat(5, 33)...)},
		[]costSeed{claudeCost("FourRecent", costOlder, flat(5, 1)...), claudeCost("FourRecent", costToday, flat(4, 9)...)},
		[]costSeed{claudeCost("FourOlder", costOlder, flat(4, 1)...), claudeCost("FourOlder", costToday, flat(5, 9)...)},
		[]costSeed{claudeCost("NoneToday", costOlder, flat(5, 1)...), claudeCost("NoneToday", costYesterday, flat(5, 9)...)},
		[]costSeed{claudeCost("OneToday", costOlder, flat(5, 1)...), claudeCost("OneToday", costYesterday, flat(4, 9)...), claudeCost("OneToday", costToday, 9)},
		// Older runs from 2 to 8 days ago: day 9 is outside, days 2 and 8 inside.
		[]costSeed{claudeCost("Edges", 9, flat(5, 100)...), claudeCost("Edges", 8, flat(3, 1)...), claudeCost("Edges", 2, flat(2, 1)...), claudeCost("Edges", costToday, flat(5, 9)...)},
		[]costSeed{claudeCost("Free", costOlder, flat(5, 0)...), claudeCost("Free", costToday, flat(5, 0)...)},
		jumped("Chat", 1, 9),
		jumped("Other", 1, 9),
		// Each harness alone has too few recent sessions for "Split".
		[]costSeed{claudeCost("Split", costOlder, flat(5, 1)...), claudeCost("Split", costToday, flat(3, 9)...),
			{spendstore.HarnessCodex, "Split", costToday, flat(3, 9)},
			{spendstore.HarnessCodex, "Codex only", costOlder, flat(5, 1)}, {spendstore.HarnessCodex, "Codex only", costToday, flat(5, 4)}},
	)...)
	checkAt(t, h, costToday)

	d := " " + costDay(costToday) + " "
	wantWarned(t, h,
		"Claude/Edges"+d+"9 1",
		"Claude/Exact"+d+"3 2",
		"Claude/OneToday"+d+"9 1",
		"Claude/Population"+d+"33 10",
		"Codex/Codex only"+d+"4 1",
	)
}

func slicesOf(groups ...[]costSeed) []costSeed {
	var out []costSeed
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

func TestCostJump_ASessionOverMidnightCountsOnItsFirstDay(t *testing.T) {
	t.Parallel()
	h := startCosts(t, claudeCost("Night", costOlder, flat(5, 1)...), claudeCost("Night", costToday, flat(4, 6)...))
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// The fifth recent session starts yesterday and ends today.
	rec := func(id string, ago int) spendstore.Record {
		return spendstore.Record{ID: id, Harness: spendstore.HarnessClaude, Root: "night", Group: "Night", Day: costDay(ago), At: costTime(ago), Dollars: 3}
	}
	if err := st.InsertAll([]spendstore.Record{rec("n1", costYesterday), rec("n2", costToday)}); err != nil {
		t.Fatal(err)
	}
	checkAt(t, h, costToday)
	wantWarned(t, h, "Claude/Night "+costDay(costToday)+" 6 1")
}

func TestCostJump_WarnsAgainAfterThreeFullDaysWithoutAJump(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		// checks are the days ago of each check, oldest first.
		checks []int
		want   []int
	}{
		"later the same day and the next days": {checks: []int{6, 6, 5, 4, 3, 2, 1}, want: []int{6}},
		"two full days between":                {checks: []int{6, 3}, want: []int{6}},
		"three full days between":              {checks: []int{6, 2}, want: []int{6, 2}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Each day costs ten times the one before, so the rule is met on every one.
			seeds := []costSeed{claudeCost("Design", 11, flat(5, 0.001)...)}
			for i, ago := range []int{6, 5, 4, 3, 2, 1} {
				seeds = append(seeds, claudeCost("Design", ago, flat(5, math.Pow10(i))...))
			}
			h := startCosts(t, seeds...)
			for _, ago := range tc.checks {
				checkAt(t, h, ago)
			}
			var days []string
			for _, ago := range tc.want {
				days = append(days, costDay(ago))
			}
			var got []string
			for _, c := range costRead(t, h, apiclient.SpendQuery{}).CostPerSession {
				for _, g := range c.Groups {
					for _, w := range g.Warnings {
						got = append(got, w.Day)
					}
				}
			}
			if !reflect.DeepEqual(got, days) {
				t.Errorf("warning days = %v, want %v", got, days)
			}
		})
	}
}

func TestCostJump_WarningsOutliveARestartAndTheSpendData(t *testing.T) {
	t.Parallel()
	h := startCosts(t, jumped("Design", 1, 4)...)
	checkAt(t, h, costToday)
	want := "Claude/Design " + costDay(costToday) + " 4 1"

	h.Restart(t)
	checkAt(t, h, costToday)
	wantWarned(t, h, want)

	h.RestartAfter(t, func() {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Remove(filepath.Join(h.StateDir, spendstore.FileName+suffix)); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
	})
	wantWarned(t, h, want)
	got := costRead(t, h, apiclient.SpendQuery{Group: "Design"})
	if w := warned(got); !reflect.DeepEqual(w, []string{want}) {
		t.Errorf("Design warnings = %q, want %q", w, want)
	}
	if g := got.CostPerSession[0].Groups; len(g) != 1 || g[0].Days == nil || len(g[0].Days) != 0 {
		t.Errorf("groups without sessions = %+v; want Design with an empty days list", g)
	}
	if w := warned(costRead(t, h, apiclient.SpendQuery{Group: "Queue"})); len(w) != 0 {
		t.Errorf("Queue warnings = %q, want none", w)
	}
	if w := warned(costRead(t, h, apiclient.SpendQuery{From: costDay(3), To: costDay(1)})); len(w) != 0 {
		t.Errorf("warnings before today = %q, want none", w)
	}

	// Later cost changes leave the stored values.
	seedCosts(t, h, jumped("Design", 2, 40)...)
	checkAt(t, h, costToday)
	wantWarned(t, h, want)

	data, err := os.ReadFile(filepath.Join(h.StateDir, costFile))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Warnings []map[string]any `json:"warnings"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Warnings) != 1 || file.Warnings[0]["sent"] != true {
		t.Errorf("stored warnings = %v; want one with sent true", file.Warnings)
	}
}

func TestCostJump_AFailedSaveWarnsOnTheNextCheck(t *testing.T) {
	t.Parallel()
	h := startCosts(t, jumped("Design", 1, 4)...)
	// An open handle keeps the store's WAL files, so it opens in a dir that takes
	// no new file.
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.FirstSpendDay(spendstore.HarnessClaude); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(h.StateDir, 0o500); err != nil {
		t.Fatal(err)
	}
	restore := func() {
		if err := os.Chmod(h.StateDir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	defer restore()
	err = server.SessionCostOf(h.Server).CheckAt(costTime(costToday))
	if err == nil || !strings.Contains(err.Error(), costFile) {
		t.Fatalf("CheckAt = %v; want the save of %s to fail", err, costFile)
	}
	restore()
	wantWarned(t, h)

	checkAt(t, h, costToday)
	wantWarned(t, h, "Claude/Design "+costDay(costToday)+" 4 1")
}

func TestCostJump_AnUnreadableFileFailsTheCheckAndStays(t *testing.T) {
	t.Parallel()
	h := startCosts(t, jumped("Design", 1, 4)...)
	path := filepath.Join(h.StateDir, costFile)
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := server.SessionCostOf(h.Server).CheckAt(costTime(costToday)); err == nil {
		t.Error("CheckAt = nil; want an error")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "{broken" {
		t.Errorf("file = %q; want it left alone", data)
	}
	// The Spend page still reads.
	wantWarned(t, h)
}

func TestCostJump_TheServerChecksAfterTheFirstTokenCollection(t *testing.T) {
	t.Parallel()
	// The check's clock is a day behind, so the stored day shows it was used.
	h := servertest.Start(t, func(c *server.Config) {
		c.TokenPollInterval = 500 * time.Millisecond
		c.CostJumpNow = func() time.Time { return costTime(costYesterday) }
	})
	h.RestartAfter(t, func() {
		seedCosts(t, h, claudeCost("Design", 5, flat(5, 1)...), claudeCost("Design", costYesterday, flat(5, 4)...))
	})
	entered, release := make(chan struct{}, 1), make(chan struct{})
	h.Server.Limits().SetClaudeCollect(func(migrations.ClaudeCollect) (migrations.ClaudeCollectResult, error) {
		select {
		case entered <- struct{}{}:
		default:
		}
		<-release
		return migrations.ClaudeCollectResult{}, nil
	})
	path := filepath.Join(h.StateDir, costFile)
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("no token collection")
	}
	_, err := os.Stat(path)
	close(release)
	if !os.IsNotExist(err) {
		t.Fatalf("warnings file during the first collection: %v; want none", err)
	}
	servertest.WaitFor(t, 10*time.Second, "a warning stored after the first token collection", func() bool {
		return len(warned(costRead(t, h, apiclient.SpendQuery{}))) > 0
	})
	wantWarned(t, h, "Claude/Design "+costDay(costYesterday)+" 4 1")
}
