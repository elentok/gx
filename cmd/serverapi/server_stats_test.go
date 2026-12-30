package serverapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/claudeusage"
	"github.com/elentok/gx/server/wire/limitburn"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/server/wire/statsspend"
)

func TestServerTips_HasJSONFlag(t *testing.T) {
	c, _, err := serverParent(Deps{}).Find([]string{"tips"})
	if err != nil || c.RunE == nil {
		t.Fatalf("server tips = %v, err %v; want a runnable verb", c, err)
	}
	if c.Flags().Lookup("json") == nil {
		t.Error("server tips has no --json")
	}
}

func TestServerTips_TextListsTheFolders(t *testing.T) {
	var buf bytes.Buffer
	tip := wire.Tip{ID: "spotlight", Title: "Keep worktrees out of Spotlight", Body: "steps", Folders: []string{"/repo/.worktrees"}}
	if err := printTips(&buf, []wire.Tip{tip}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{tip.Title, "/repo/.worktrees"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("output lacks %q: %s", want, buf.String())
		}
	}
}

func TestServerStats_HasJSONRangeAndProjectFlags(t *testing.T) {
	c, _, err := serverParent(Deps{}).Find([]string{"stats"})
	if err != nil || c.RunE == nil {
		t.Fatalf("server stats = %v, err %v; want a runnable verb", c, err)
	}
	for _, flag := range []string{"json", "range", "project", "include-dev"} {
		if c.Flags().Lookup(flag) == nil {
			t.Errorf("server stats has no --%s", flag)
		}
	}
}

func runStatsPins(t *testing.T, h *servertest.Harness, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	d := Deps{Env: cmdbase.Env{
		Stdout:    &out,
		NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
	}}
	if err := execute(t, append([]string{"server", "stats", "pins"}, args...), d); err != nil {
		t.Fatalf("server stats pins %v: %v", args, err)
	}
	return out.String()
}

func TestServerStatsSpend_JSONCarriesTheGroupFilter(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	for _, group := range []string{"", "Design"} {
		var out bytes.Buffer
		d := Deps{Env: cmdbase.Env{Stdout: &out, NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}
		args := []string{"server", "stats", "spend", "--json"}
		if group != "" {
			args = append(args, "--group", group)
		}
		if err := execute(t, args, d); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		var got statsspend.Spend
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatalf("output is not the route's JSON: %v\n%s", err, out.String())
		}
		if got.Group != group || got.Windows == nil || got.Coverage == nil || got.Groups == nil {
			t.Errorf("--group %q: got %+v", group, got)
		}
	}
}

func TestServerStatsSpend_JSONRangeTotalsTheStoredDollars(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	day := time.Now().AddDate(0, 0, -2)
	start := time.Date(day.Year(), day.Month(), day.Day(), 10, 0, 0, 0, time.Local)
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i, dollars := range []float64{0.25, 0.5} {
		r := spendstore.Record{ID: "r/" + strconv.Itoa(i), Harness: spendstore.HarnessClaude, At: start.Add(time.Duration(i) * time.Hour), Day: start.Format(time.DateOnly), Group: "Design", Dollars: dollars}
		if err := st.Upsert(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	d := Deps{Env: cmdbase.Env{Stdout: &out, NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}
	args := []string{"server", "stats", "spend", "--json", "--from", start.Format(time.DateOnly), "--to", time.Now().Format(time.DateOnly)}
	if err := execute(t, args, d); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	var got statsspend.Spend
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not the route's JSON: %v\n%s", err, out.String())
	}
	if got.Error != "" || len(got.Windows) != 2 || got.Windows[0].Harness != "Claude" || got.Windows[0].Total != 0.75 || got.Windows[1].Empty != "No Codex spend in this range" {
		t.Errorf("want Claude $0.75 and an empty Codex card, got %+v", got)
	}
}

// seedStepSpend stores a Merge step record and a "Merge, no step" record, and
// returns the spend --json args for a range holding them.
func seedStepSpend(t *testing.T, h *servertest.Harness) []string {
	t.Helper()
	day := time.Now().AddDate(0, 0, -2)
	start := time.Date(day.Year(), day.Month(), day.Day(), 10, 0, 0, 0, time.Local)
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range []struct {
		group, step string
		dollars     float64
	}{{"Merge", "merge", 1}, {"Merge", spendstore.StepNone, 2}, {"Triage", spendstore.StepNone, 4}} {
		rec := spendstore.Record{ID: "r/" + strconv.Itoa(i), Harness: spendstore.HarnessClaude, At: start.Add(time.Duration(i) * time.Hour), Day: start.Format(time.DateOnly), Group: r.group, Step: r.step, Dollars: r.dollars}
		if err := st.Upsert(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return []string{"server", "stats", "spend", "--json", "--from", start.Format(time.DateOnly), "--to", time.Now().Format(time.DateOnly)}
}

func runSpendJSON(t *testing.T, h *servertest.Harness, args []string) statsspend.Spend {
	t.Helper()
	var out bytes.Buffer
	d := Deps{Env: cmdbase.Env{Stdout: &out, NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}
	if err := execute(t, args, d); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	var got statsspend.Spend
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not the route's JSON: %v\n%s", err, out.String())
	}
	return got
}

func TestServerStatsSpend_JSONStepSplitCarriesEntries(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	args := append(seedStepSpend(t, h), "--split", "step")
	got := runSpendJSON(t, h, args)
	want := []statsspend.Entry{{Key: "merge", Label: "Merge"}, {Key: "group:Merge", Label: "Merge, no step"}, {Key: "group:Triage", Label: "Triage"}}
	if got.Split != "step" || len(got.Entries) != len(want) {
		t.Fatalf("split %q entries %+v; want step and %+v", got.Split, got.Entries, want)
	}
	for _, e := range want {
		if !slices.Contains(got.Entries, e) {
			t.Errorf("entries %+v lack %+v", got.Entries, e)
		}
	}
}

func TestServerStatsSpend_JSONStepKeyKeepsMergeAndMergeNoStepApart(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	base := append(seedStepSpend(t, h), "--split", "step")
	for key, total := range map[string]float64{"merge": 1, "group:Merge": 2} {
		got := runSpendJSON(t, h, append(slices.Clone(base), "--step-key", key))
		if got.StepKey != key || len(got.Windows) == 0 || got.Windows[0].Total != total {
			t.Errorf("--step-key %q: step_key %q windows %+v; want Claude total %v", key, got.StepKey, got.Windows, total)
		}
	}
}

func TestServerStatsSpend_JSONUnknownStepKeyIsEmpty(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	got := runSpendJSON(t, h, append(seedStepSpend(t, h), "--split", "step", "--step-key", "nope"))
	if got.Error != "" || len(got.Windows) == 0 || got.Windows[0].Total != 0 {
		t.Errorf("unknown key: want an empty result without error, got %+v", got)
	}
}

func TestServerStatsSpend_JSONCarriesTheCostPerSession(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	args, _ := seedSpikeDays(t, h)
	got := runSpendJSON(t, h, append(args, "--json"))
	if len(got.CostPerSession) != 2 || len(got.CostPerSession[0].Groups) != 1 {
		t.Fatalf("cost_per_session = %+v; want Claude with one group and Codex", got.CostPerSession)
	}
	if g := got.CostPerSession[0].Groups[0]; g.Group != "Merge" || len(g.Days) != 9 {
		t.Errorf("group = %+v; want Merge over nine days", g)
	}
}

func TestServerStatsSpend_HelpNamesTheStepFlags(t *testing.T) {
	c, _, err := serverParent(Deps{}).Find([]string{"stats", "spend"})
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"split", "step-key", "step", "group"} {
		if c.Flags().Lookup(flag) == nil {
			t.Errorf("server stats spend has no --%s", flag)
		}
	}
}

// seedSpikeDays seeds eight quiet days of $1 and one $50 day after them, all
// before today. It returns the args of a ranged read and the spike bar start.
func seedSpikeDays(t *testing.T, h *servertest.Harness) (args []string, spike time.Time) {
	t.Helper()
	today := time.Now()
	first := time.Date(today.Year(), today.Month(), today.Day()-12, 0, 0, 0, 0, time.Local)
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i := range 9 {
		day := first.AddDate(0, 0, i)
		dollars := 1.0
		if i == 8 {
			dollars, spike = 50, day.Add(10*time.Hour)
		}
		rec := spendstore.Record{ID: "r/" + strconv.Itoa(i), Harness: spendstore.HarnessClaude, At: day.Add(10 * time.Hour), Day: day.Format(time.DateOnly), Root: "sess-" + strconv.Itoa(i), Group: "Merge", Step: "merge", Dollars: dollars}
		if err := st.Upsert(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return []string{"server", "stats", "spend", "--from", first.Format(time.DateOnly), "--to", today.Format(time.DateOnly)}, spike
}

func runSpendText(t *testing.T, h *servertest.Harness, args []string) string {
	t.Helper()
	var out bytes.Buffer
	d := Deps{Env: cmdbase.Env{Stdout: &out, NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}
	if err := execute(t, args, d); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

func TestServerStatsSpend_JSONMarksTheSpikeBarWithTheUsualBar(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	args, spike := seedSpikeDays(t, h)
	got := runSpendJSON(t, h, append(args, "--json"))
	win := got.Windows[0]
	var marked []float64
	for _, b := range win.Bars {
		if b.Spike {
			marked = append(marked, b.Dollars)
			if !b.At.Equal(spike) {
				t.Errorf("marked bar starts %v, want %v", b.At, spike)
			}
		}
	}
	if len(marked) != 1 || marked[0] != 50 || win.UsualBar != 1 {
		t.Errorf("marked %v, usual bar %v; want one $50 bar and usual $1", marked, win.UsualBar)
	}
}

func TestServerStatsSpend_TextPrintsMarkedBarAndSessionsWithSteps(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	args, spike := seedSpikeDays(t, h)
	sess := []string{"--sessions-harness", "claude", "--sessions-at", strconv.FormatInt(spike.Unix(), 10)}

	got := runSpendJSON(t, h, append(slices.Clone(args), append(sess, "--json")...))
	if got.Sessions == nil || len(got.Sessions.Rows) != 1 {
		t.Fatalf("sessions = %+v; want one row", got.Sessions)
	}
	row := got.Sessions.Rows[0]
	if row.Group != "Merge" || row.Dollars != 50 || len(row.Steps) != 1 {
		t.Errorf("row = %+v; want Merge, $50, one step", row)
	}

	lines := strings.Split(strings.TrimSpace(runSpendText(t, h, append(slices.Clone(args), sess...))), "\n")
	wantBar := spike.Format(time.RFC3339) + "\t$50.00\t$1.00"
	wantRow := row.Name + "\tMerge\t$50.00\t" + row.Link
	wantStep := "\t" + row.Steps[0].Label + "\t$50.00"
	if !slices.Contains(lines, wantBar) {
		t.Errorf("no marked-bar line %q in %q", wantBar, lines)
	}
	i := slices.Index(lines, wantRow)
	if i < 0 || i+1 >= len(lines) || lines[i+1] != wantStep {
		t.Errorf("want session line %q then step line %q in %q", wantRow, wantStep, lines)
	}
}

func TestServerStatsSpend_JSONUnknownKeyGivesNoSessionsAndExitsZero(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	args, spike := seedSpikeDays(t, h)
	got := runSpendJSON(t, h, append(args, "--json", "--sessions-harness", "claude", "--sessions-at", strconv.FormatInt(spike.Unix(), 10), "--step-key", "nope"))
	if got.Error != "" || got.Sessions == nil || len(got.Sessions.Rows) != 0 {
		t.Errorf("unknown filter key: want an empty list and no error, got %+v", got.Sessions)
	}
}

func TestServerStatsSpend_HelpNamesTheSessionsFlags(t *testing.T) {
	c, _, err := serverParent(Deps{}).Find([]string{"stats", "spend"})
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"sessions-harness", "sessions-limit", "sessions-at"} {
		if c.Flags().Lookup(flag) == nil {
			t.Errorf("server stats spend has no --%s", flag)
		}
	}
}

func TestServerStatsSpend_JSONStepReturnsThePreviousWindow(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	now := time.Now()
	at := func(d time.Duration) int64 { return now.Add(d).Unix() }
	sample := func(received, resets time.Duration) wire.LimitSample {
		return wire.LimitSample{LimitID: wire.LimitIDClaude5h, UsedPercentage: 20, ResetsAt: at(resets), ReceivedAt: at(received)}
	}
	// One finished window (reset 3h ago) and the current one (reset in 2h).
	err := limits.SeedHistory(h.StateDir, map[string][]wire.LimitSample{wire.LimitIDClaude5h: {sample(-4*time.Hour, -3*time.Hour), sample(-10*time.Minute, 2*time.Hour)}})
	if err != nil {
		t.Fatal(err)
	}
	h.Restart(t)

	run := func(args ...string) (statsspend.Spend, error) {
		var out bytes.Buffer
		d := Deps{Env: cmdbase.Env{Stdout: &out, NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}
		err := execute(t, append([]string{"server", "stats", "spend", "--json"}, args...), d)
		var got statsspend.Spend
		if err == nil {
			if err := json.Unmarshal(out.Bytes(), &got); err != nil {
				t.Fatalf("output is not the route's JSON: %v\n%s", err, out.String())
			}
		}
		return got, err
	}
	step := wire.LimitIDClaude5h + "@" + strconv.FormatInt(at(-3*time.Hour)-5*3600, 10)
	got, err := run("--step", step)
	if err != nil {
		t.Fatalf("--step %s: %v", step, err)
	}
	w := got.Windows[0]
	if w.LimitID != wire.LimitIDClaude5h || w.End.Unix() != at(-3*time.Hour) || w.NextStart == 0 || w.BarMinutes != 15 || w.NoReading {
		t.Errorf("--step %s returned %+v, want the finished window with a next one", step, w)
	}
	if _, err := run("--step", wire.LimitIDClaude5h+"@1"); err == nil || !strings.Contains(err.Error(), "window") {
		t.Errorf("a step with no window: err %v, want a readable error", err)
	}
}

func TestServerStats_JSONHoldsClaudeUsageLikeTheEndpoint(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	day := time.Now().AddDate(0, 0, -2)
	start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.Local)
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	resp := func(id, project, group, reason string, out int64, dollars float64) {
		t.Helper()
		err := st.Upsert(spendstore.Record{ID: id, Harness: spendstore.HarnessClaude, At: start.Add(time.Hour), Day: start.Format(tokenledger.DayLayout), Project: project, Group: group, Reason: reason, Output: out, Dollars: dollars})
		if err != nil {
			t.Fatal(err)
		}
	}
	resp("a/1", "demo", tokenledger.GroupChat, "", 5, 0.25)
	resp("b/1", "demo", tokenledger.GroupOther, "unknown launch", 1, 0.125)
	resp("c/1", "", tokenledger.GroupOther, "missing opening", 2, 0.5)
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"", "demo"} {
		args := []string{"server", "stats", "--json", "--range", "30"}
		if project != "" {
			args = append(args, "--project", project)
		}
		var out bytes.Buffer
		d := Deps{Env: cmdbase.Env{Stdout: &out, NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}
		if err := execute(t, args, d); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		var got statspage.Stats
		if err := json.Unmarshal(out.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		want, err := h.Client.Reads.Stats(context.Background(), 30, project, false)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got.ClaudeUsage, want.ClaudeUsage) {
			t.Errorf("project %q: CLI claude_usage differs from the endpoint:\n%+v\n%+v", project, got.ClaudeUsage, want.ClaudeUsage)
		}
		var seen claudeusage.Day
		for _, d := range got.ClaudeUsage.Days {
			if d.Day == start.Format(tokenledger.DayLayout) {
				seen = d
			}
		}
		other := claudeusage.UsageGroup{}
		for _, g := range seen.Groups {
			if g.Group == tokenledger.GroupOther {
				other = g
			}
		}
		wantReasons, wantOther := 2, 0.625
		if project == "demo" {
			wantReasons, wantOther = 1, 0.125
		}
		if seen.Coverage != claudeusage.CoverageObserved || len(other.Reasons) != wantReasons || other.Dollars != wantOther {
			t.Errorf("project %q: day = %+v, want observed Other of %v over %d reasons", project, seen, wantOther, wantReasons)
		}
	}
}

func TestServerStats_BadRangeReadsAsTheServersMessage(t *testing.T) {
	t.Parallel()
	h, _ := servertest.StartWeb(t)
	d := Deps{Env: cmdbase.Env{
		Stdout:    &bytes.Buffer{},
		NewClient: func() (*apiclient.Client, error) { return h.Client, nil },
	}}
	err := execute(t, []string{"server", "stats", "--range", "7"}, d)
	if err == nil || err.Error() != "range must be 14, 30 or 90" {
		t.Errorf("error = %v, want the server's message alone", err)
	}
}

func TestServerStats_NoServerKeepsTheHint(t *testing.T) {
	t.Parallel()
	d := Deps{Env: cmdbase.Env{
		Stdout:    &bytes.Buffer{},
		NewClient: func() (*apiclient.Client, error) { return apiclient.New("/nonexistent-gx-root/s.sock"), nil },
	}}
	err := execute(t, []string{"server", "stats"}, d)
	if err == nil || !strings.Contains(err.Error(), "is `gx server` running?") {
		t.Errorf("error = %v, want the running? hint", err)
	}
}

func TestServerStatsPins_PrintsThePinsInOrder(t *testing.T) {
	t.Parallel()
	h, url := servertest.StartWeb(t)
	if out := runStatsPins(t, h); out != "" {
		t.Errorf("nothing pinned printed %q, want nothing", out)
	}

	base := servertest.WebBase(url)
	cookie := servertest.Login(t, h.StateDir, base)
	for _, id := range []string{"cost", "burn"} {
		code, body := servertest.WebPostJSON(t, base+"/v1/stats/pins", `{"id":"`+id+`","pinned":true}`, cookie, "", servertest.JSONPost(base))
		if code != http.StatusOK {
			t.Fatalf("pin %s = %d %q", id, code, body)
		}
	}

	if out := runStatsPins(t, h); out != "cost\nburn\n" {
		t.Errorf("pins = %q, want cost then burn", out)
	}
	var got ops.StatsPins
	if err := json.Unmarshal([]byte(runStatsPins(t, h, "--json")), &got); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.IDs, []string{"cost", "burn"}) {
		t.Errorf("--json ids = %q, want cost then burn", got.IDs)
	}
}

func TestServerStats_JSONHoldsLimitBurnSeries(t *testing.T) {
	s := statspage.Stats{LimitBurn: statspage.StatsLimitBurns{
		ClaudeWeekly: statspage.StatsLimitBurn{
			Days:     []limitburn.LimitBurnDay{{Date: "2026-11-01", Burn: 7}},
			Sum:      7,
			Forecast: &limitburn.LimitForecast{Status: limitburn.LimitForecastProjected, Pace: 7},
		},
	}}
	var buf bytes.Buffer
	if err := cmdbase.EncodeProvenance(&buf, s, cmdbase.ViaServer, cmdbase.CallerActor(func() (string, error) { return "", nil })); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"limit_burn"`, `"claude_weekly"`, `"codex_5h"`, `"reset_day"`, `"forecast"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--json output lacks %s: %s", want, buf.String())
		}
	}
}

func TestServerStats_JSONHoldsClaudeSpend(t *testing.T) {
	avg := 4.5
	s := statspage.Stats{ClaudeSpend: spendlimit.StatsSpend{
		HasSamples: true, Currency: "$", WeekAverage: &avg,
		Days:  []spendlimit.StatsSpendDay{{Date: "2026-11-01", Amount: 4.5}},
		Limit: &spendlimit.SpendLimit{Used: 40, Limit: 100},
	}}
	var buf bytes.Buffer
	if err := cmdbase.EncodeProvenance(&buf, s, cmdbase.ViaServer, cmdbase.CallerActor(func() (string, error) { return "", nil })); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"claude_spend"`, `"has_samples"`, `"week_average"`, `"no_data"`, `"limit"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--json output lacks %s: %s", want, buf.String())
		}
	}
}

func TestServerStats_TextAndJSONCarryLaunch(t *testing.T) {
	med, share := int64(12500), 0.75
	s := statspage.Stats{Launch: statspage.StatsLaunch{Count: 4, MedianMs: &med, ShareUnderTgt: &share, TargetMs: 15000}}
	var text bytes.Buffer
	if err := printStats(&text, s, false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"12.5s", "75%"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("text lacks %s: %s", want, text.String())
		}
	}
	var buf bytes.Buffer
	if err := cmdbase.EncodeProvenance(&buf, s, cmdbase.ViaServer, cmdbase.CallerActor(func() (string, error) { return "", nil })); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"launch"`, `"median_ms"`, `"share_under_target"`, `"step_median_ms"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--json output lacks %s: %s", want, buf.String())
		}
	}
}

func TestServerStats_JSONHoldsGrillingSeries(t *testing.T) {
	s := statspage.Stats{Grilling: statspage.StatsGrilling{
		Words:     []statspage.StatsAmount{{Value: 12}},
		Questions: []statspage.StatsAmount{{NoData: true}},
	}}
	var buf bytes.Buffer
	if err := cmdbase.EncodeProvenance(&buf, s, cmdbase.ViaServer, cmdbase.CallerActor(func() (string, error) { return "", nil })); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"grilling"`, `"words"`, `"questions"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("--json output lacks %s: %s", want, buf.String())
		}
	}
}

func TestServerStats_RangeHelpNamesTheOfferedRanges(t *testing.T) {
	got := newServerStatsCmd(Deps{}).Flags().Lookup("range").Usage
	if want := "days to cover: 14, 30 or 90 (default 14)"; got != want {
		t.Errorf("--range help = %q, want %q", got, want)
	}
}

func f64(v float64) *float64 { return &v }

func TestServerStats_TextEndsWithWebPerformanceBlock(t *testing.T) {
	// A two-week window early in the week holds fewer than 14 days.
	days := []string{"d1", "d2", "d3", "d4", "d5", "d6", "d7", "d8", "d9"}
	zeros := make([]int, len(days))
	s := statspage.Stats{Range: 14, Days: days, Throughput: statspage.StatsThroughput{
		TicketsMerged: zeros, EpicsMerged: zeros, DesignsCompleted: zeros,
	}}
	s.WebPerformance.HardLoads = []statspage.StatsWebPerfCard{
		{Metric: "lcp", Count: 40, P75: f64(2100), Status: "good", ChangePct: f64(-5)},
		{Metric: "cls", Count: 40, P75: f64(0.12), Status: "needs-improvement"},
	}
	s.WebPerformance.RouteChanges = []statspage.StatsWebPerfCard{
		{Metric: "route_ready", Count: 9, P75: f64(300)},
	}
	s.WebPerformance.BuildStrip = &statspage.StatsWebPerfBuildStrip{
		Current:      statspage.StatsWebPerfBuild{BuildID: "b2", WebVersion: "1.1"},
		LCPChangePct: f64(12.5),
	}
	var buf bytes.Buffer
	if err := printStats(&buf, s, false); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	i := strings.Index(out, "web performance")
	if i < 0 {
		t.Fatalf("no web performance block: %s", out)
	}
	block := out[i:]
	for _, want := range []string{"9 days", "dev samples hidden", "lcp", "2100", "count 40", "good", "needs-improvement", "route_ready", "b2", "+12.5%", "inp -", "launch: no data"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q: %s", want, out)
		}
	}
	if n := strings.Count(block, "\n"); n > 15 {
		t.Errorf("block has %d lines, want at most 15: %s", n, block)
	}
}

func TestServerStats_NoWebPerformanceSamplesIsOneLine(t *testing.T) {
	var buf bytes.Buffer
	if err := printStats(&buf, statspage.Stats{}, false); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasSuffix(out, "launch: no data\nweb performance: no samples\n") {
		t.Errorf("output = %q, want launch line then the one-line block", out)
	}
}
