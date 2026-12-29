package stats

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

// stepRecords has one record per label case, $1, $2, $4 ... apart so a total
// names the records it holds.
var stepRecords = []struct {
	harness, group, step string
	dollars              float64
}{
	{spendstore.HarnessClaude, "Queue implement", "implementation", 1},
	{spendstore.HarnessClaude, "Queue", "merge", 2},
	{spendstore.HarnessClaude, "Triage", spendstore.StepNone, 4},
	{spendstore.HarnessClaude, "Merge", spendstore.StepNone, 8},
	{spendstore.HarnessClaude, "Queue", spendstore.StepOld, 16},
	{spendstore.HarnessClaude, "Design", spendstore.StepOld, 32},
	{spendstore.HarnessClaude, "Triage", spendstore.StepOld, 64},
	{spendstore.HarnessCodex, "Other", spendstore.StepNone, 128},
}

var stepNow = utc(3, 10, 12)

func stepRig(t *testing.T) *Stats {
	t.Helper()
	g := limits.Gateway{Limit: gwStored(gwSample(spendwire.SpendPeriodWeekly, utc(3, 14, 3), stepNow, 30))}
	s := gatewayRig(t, g)
	st, err := spendstore.Open(filepath.Join(s.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range stepRecords {
		at := stepNow.Add(-time.Duration(i+1) * time.Minute)
		rec := spendstore.Record{ID: "s" + strconv.Itoa(i), Harness: r.harness, Day: at.Local().Format(time.DateOnly), At: at, Group: r.group, Step: r.step, Dollars: r.dollars}
		if err := st.Upsert(rec); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return s
}

func gwOf(t *testing.T, s *Stats, v *spendView) (statsspend.Spend, statsspend.Window) {
	t.Helper()
	out, err := s.buildSpend(v, nil, stepNow)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range out.Windows {
		if w.Gateway != nil {
			return out, w
		}
	}
	t.Fatalf("no gateway window")
	return out, statsspend.Window{}
}

func entryMap(out statsspend.Spend) map[string]string {
	m := map[string]string{}
	for _, e := range out.Entries {
		m[e.Key] = e.Label
	}
	return m
}

func TestSpendRead_StepSplitKeysBarsAndLabelsEveryCase(t *testing.T) {
	out, w := gwOf(t, stepRig(t), newSpendView("step", "", ""))
	want := map[string]string{
		"implementation": "Implementation",
		"merge":          "Merge",
		"group:Triage":   "Triage",
		"group:Merge":    "Merge, no step",
		"old-queue":      "Queue, no step",
		"old-design":     "Design, no step",
		"old:Triage":     "Triage",
	}
	if got := entryMap(out); !reflect.DeepEqual(got, want) {
		t.Errorf("entries = %v, want %v", got, want)
	}
	if out.Split != "step" || w.Total != 127 {
		t.Errorf("split %q, total %v", out.Split, w.Total)
	}
	sum := map[string]float64{}
	for _, b := range w.Bars {
		for k, d := range b.Groups {
			sum[k] += d
		}
	}
	wantSum := map[string]float64{"implementation": 1, "merge": 2, "group:Triage": 4, "group:Merge": 8, "old-queue": 16, "old-design": 32, "old:Triage": 64}
	if !reflect.DeepEqual(sum, wantSum) {
		t.Errorf("bar sums = %v, want %v", sum, wantSum)
	}
}

func TestSpendRead_GroupSplitKeepsGroupKeys(t *testing.T) {
	out, w := gwOf(t, stepRig(t), newSpendView("", "", ""))
	if out.Split != "group" || w.Total != 127 {
		t.Fatalf("split %q, total %v", out.Split, w.Total)
	}
	if got := entryMap(out); got["Queue"] != "Queue" || got["Triage"] != "Triage" || len(got) != 5 {
		t.Errorf("entries = %v", got)
	}
}

func TestSpendRead_StepFilterChangesBarsOnly(t *testing.T) {
	s := stepRig(t)
	all, allW := gwOf(t, s, newSpendView("step", "", ""))
	for _, c := range []struct {
		group, step string
		want        float64
	}{
		{"", "merge", 2},
		{"Queue", "", 18},
		{"Queue", "old-queue", 16},
		{"Queue", "merge", 2},
		{"Queue", "old-design", 0},
		{"", "group:Merge", 8},
		{"", "nope", 0},
	} {
		out, w := gwOf(t, s, newSpendView("step", c.group, c.step))
		if w.Total != c.want || barSum(w) != c.want {
			t.Errorf("%+v: total %v, bars %v", c, w.Total, barSum(w))
		}
		if *w.Gateway != *allW.Gateway || w.Gateway.Total != 127 {
			t.Errorf("%+v: head totals changed: %v %v", c, w.Gateway.Total, w.Gateway.Share)
		}
		if !reflect.DeepEqual(out.Entries, all.Entries) || !reflect.DeepEqual(out.Groups, all.Groups) {
			t.Errorf("%+v: entries or groups changed", c)
		}
	}
}

func TestSpendRead_PastStepParamIsNotTheStepFilter(t *testing.T) {
	s := stepRig(t)
	rec := httptest.NewRecorder()
	s.readSpend(rec, httptest.NewRequest(http.MethodGet, "/v1/stats/spend?step=nope", nil))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400 for a bad past-window step", rec.Code)
	}
	rec = httptest.NewRecorder()
	s.readSpend(rec, httptest.NewRequest(http.MethodGet, "/v1/stats/spend?split=step&step_key=nope", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("unknown step_key: status = %d, want 200", rec.Code)
	}
}

func TestSpendRange_FollowsSplitAndStepFilter(t *testing.T) {
	s := stepRig(t)
	now := stepNow.Local().Add(time.Hour)
	day := stepNow.Local().Format(time.DateOnly)
	read := func(v *spendView) statsspend.Spend {
		out, err := s.buildSpendRange(v, day, day, now)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	out := read(newSpendView("step", "", "old-queue"))
	if out.Windows[0].Total != 16 || out.Windows[1].Total != 0 {
		t.Errorf("totals = %v, %v", out.Windows[0].Total, out.Windows[1].Total)
	}
	if got := entryMap(out); got["old-queue"] != "Queue, no step" || got["outside"] != "Outside gx" || got["merge"] != "Merge" {
		t.Errorf("entries = %v", got)
	}
	out = read(newSpendView("step", "", "outside"))
	if out.Windows[1].Total != 128 {
		t.Errorf("codex outside total = %v", out.Windows[1].Total)
	}
	out = read(newSpendView("step", "", "unknown"))
	if out.Windows[0].Total != 0 || out.Windows[1].Total != 0 || out.Error != "" {
		t.Errorf("unknown key: %+v", out)
	}
}

func TestSpendRange_EmptyStepFilterNamesTheLabel(t *testing.T) {
	s := stepRig(t)
	now := stepNow.Local().Add(time.Hour)
	day := stepNow.Local().Format(time.DateOnly)
	out, err := s.buildSpendRange(newSpendView("", "", "verify"), day, day, now)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := out.Windows[0].Empty, "No Verify spend for Claude in this range"; got != want {
		t.Errorf("empty = %q, want %q", got, want)
	}
}

func TestSpendRead_GroupSplitListsStepsWithLabels(t *testing.T) {
	out, _ := gwOf(t, stepRig(t), newSpendView("", "", "old-queue"))
	got := map[string]string{}
	for _, e := range out.Steps {
		got[e.Key] = e.Label
	}
	if got["old-queue"] != "Queue, no step" || got["merge"] != "Merge" || len(got) != 7 {
		t.Errorf("steps = %v", got)
	}
}

func TestSpendRead_EarlyReturnsKeepParamsAndEmptyLists(t *testing.T) {
	s := stepRig(t)
	now := stepNow.Local()
	for _, c := range []struct {
		name string
		read func(*spendView) statsspend.Spend
	}{
		{"bad step value", func(v *spendView) statsspend.Spend {
			out, err := s.buildSpend(v, []string{"nope"}, now)
			if err == nil {
				t.Error(`buildSpend(step "nope") err = nil, want an error`)
			}
			return out
		}},
		{"to before from", func(v *spendView) statsspend.Spend {
			out, err := s.buildSpendRange(v, "2026-03-10", "2026-03-09", now)
			if err != nil || out.Error == "" {
				t.Errorf("buildSpendRange: err %v, Error %q, want a range error", err, out.Error)
			}
			return out
		}},
	} {
		out := c.read(newSpendView("step", "Queue", "merge"))
		if out.Split != "step" || out.Group != "Queue" || out.StepKey != "merge" {
			t.Errorf("%s: split %q, group %q, step key %q", c.name, out.Split, out.Group, out.StepKey)
		}
		if !reflect.DeepEqual(out.Groups, []string{}) || !reflect.DeepEqual(out.Entries, []statsspend.Entry{}) || !reflect.DeepEqual(out.Steps, []statsspend.Entry{}) {
			t.Errorf("%s: groups %#v, entries %#v, steps %#v, want empty non-nil", c.name, out.Groups, out.Entries, out.Steps)
		}
	}
}

func TestStepEntry_OldQueueGroups(t *testing.T) {
	for _, g := range []string{"Queue", "Queue implement", "Queue verify", "Queue CI fix", "Queue PR text", "Code review", "Merge"} {
		if key, label := stepEntry("claude", g, spendstore.StepOld); key != "old-queue" || label != "Queue, no step" {
			t.Errorf("stepEntry(%q, StepOld) = %q, %q", g, key, label)
		}
	}
	for _, g := range []string{"Design", "Chat"} {
		if key, _ := stepEntry("claude", g, spendstore.StepOld); key == "old-queue" {
			t.Errorf("stepEntry(%q, StepOld) = old-queue, want not", g)
		}
	}
}

func TestStepEntry_Labels(t *testing.T) {
	for _, c := range []struct {
		harness, group, step, key, label string
	}{
		{"claude", "Queue implement", "implementation", "implementation", "Implementation"},
		{"claude", "Triage", spendstore.StepNone, "group:Triage", "Triage"},
		{"claude", "Merge", spendstore.StepNone, "group:Merge", "Merge, no step"},
		{"claude", "Code review", spendstore.StepNone, "group:Code review", "Code review, no step"},
		{"claude", "Queue CI fix", spendstore.StepOld, "old-queue", "Queue, no step"},
		{"claude", "Code review", spendstore.StepOld, "old-queue", "Queue, no step"},
		{"claude", "Design", spendstore.StepOld, "old-design", "Design, no step"},
		{"claude", "Judge", spendstore.StepOld, "old:Judge", "Judge"},
		{"codex", "Other", spendstore.StepNone, "outside", "Outside gx"},
		{"codex", "Other", spendstore.StepOld, "outside", "Outside gx"},
	} {
		if k, l := stepEntry(c.harness, c.group, c.step); k != c.key || l != c.label {
			t.Errorf("%+v: got %q %q", c, k, l)
		}
	}
}
