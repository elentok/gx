package smalltasks_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
)

type (
	cost     = statspage.StatsSmallTaskCost
	stepCost = statspage.StatsSmallTaskStepCost
)

// costRun is a merged run of one conversation. Every time in it is in minutes
// after at(0).
type costRun struct {
	project    string
	start, end int
	// steps are reported in order; a "stop" one ends the run for a while.
	steps   []costStep
	records []costRecord
}

type costStep struct {
	at   int
	name string
}

type costRecord struct {
	at       int
	dollars  float64
	subagent string
}

func minute(n int) time.Time { return at(0).Add(time.Duration(n) * time.Minute) }

func serveCost(t *testing.T, runs ...costRun) rig {
	t.Helper()
	r := serve(t)
	store, err := spendstore.Open(filepath.Join(r.h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := spendstore.SmallTasksOf(store)
	seed := func() error {
		for i, run := range runs {
			id := fmt.Sprint("run-", i)
			conv := fmt.Sprint("conv-", i)
			if err := s.AddSmallTaskRun(spendstore.SmallTaskRun{ID: id, Project: run.project, Delivery: "merge", Start: minute(run.start)}); err != nil {
				return err
			}
			if err := s.AddSmallTaskConversation(id, conv); err != nil {
				return err
			}
			for _, st := range run.steps {
				var err error
				if st.name == "stop" {
					err = s.StopSmallTaskRun(id, minute(st.at))
				} else {
					err = s.StepSmallTaskRun(id, st.name, minute(st.at))
				}
				if err != nil {
					return err
				}
			}
			if err := s.FinishSmallTaskRun(id, minute(run.end)); err != nil {
				return err
			}
			for j, rec := range run.records {
				when := minute(rec.at)
				if err := store.Upsert(spendstore.Record{ID: fmt.Sprint(id, "-", j), Harness: spendstore.HarnessClaude,
					At: when, Day: when.Format(time.DateOnly), Root: conv, Dollars: rec.dollars, Subagent: rec.subagent}); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := seed(); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r rig) smallTasks(t *testing.T, query string) (days map[string]statspage.StatsSmallTaskDay, rng statspage.StatsSmallTaskRange) {
	t.Helper()
	code, body := r.get(t, query)
	if code != http.StatusOK {
		t.Fatalf("GET /v1/stats%s = %d: %s", query, code, body)
	}
	var s statspage.Stats
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	days = map[string]statspage.StatsSmallTaskDay{}
	for i, d := range s.Throughput.SmallTasks.Days {
		days[s.Days[i]] = d
	}
	return days, s.Throughput.SmallTasks.Range
}

func checkCost(t *testing.T, what string, got, want cost) {
	t.Helper()
	if got != want {
		t.Errorf("%s: cost = %+v, want %+v", what, got, want)
	}
}

func TestSmallTask_StatsPutEachRecordInOneStep(t *testing.T) {
	t.Parallel()
	// Dollars are powers of two, so a sum names the records in it.
	cases := []struct {
		name string
		run  costRun
		want cost
	}{
		{
			"each row of the step table",
			costRun{
				start: 0, end: 100,
				// The stop and the Plan report leave 30..40 with no stretch.
				steps: []costStep{{10, "Grilling"}, {20, "Worktree"}, {30, "stop"}, {40, "Plan"}, {50, "Build"}, {60, "Check"}},
				records: []costRecord{
					{-1, 1024, ""},  // before the run
					{0, 1, ""},      // before the first stretch
					{15, 2, ""},     // inside one
					{20, 4, ""},     // where the next one starts
					{35, 8, ""},     // in the gap
					{45, 16, ""},    // Plan
					{55, 32, ""},    // Build
					{100, 64, ""},   // the run's end
					{101, 2048, ""}, // after the run
				},
			},
			cost{CostByStep: stepCost{Grilling: 3, Worktree: 4, Plan: 16, Build: 32, Check: 64, NoStep: 8}, TotalCost: 127},
		},
		{
			"both deliver steps, and subagent marks",
			costRun{
				start: 0, end: 30,
				steps: []costStep{{0, "Merge"}, {10, "Open PR"}},
				records: []costRecord{
					{5, 1, spendstore.SubagentYes},
					{15, 2, spendstore.SubagentNo},
					{25, 4, spendstore.SubagentUnknown},
				},
			},
			cost{CostByStep: stepCost{Deliver: 7}, TotalCost: 7, SubagentCost: 1},
		},
		{
			"no stretch",
			costRun{start: 0, end: 30, records: []costRecord{{5, 1, ""}}},
			cost{CostByStep: stepCost{NoStep: 1}, TotalCost: 1},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			days, rng := serveCost(t, c.run).smallTasks(t, "")
			checkCost(t, "day", days[label(0)].StatsSmallTaskCost, c.want)
			checkCost(t, "range", rng.StatsSmallTaskCost, c.want)
		})
	}
}

func TestSmallTask_StatsPutCostOnTheRunsEndDayUnderTheProjectFilter(t *testing.T) {
	t.Parallel()
	const dayBefore = -60 // at(0) is half past midnight
	r := serveCost(t,
		costRun{project: "p", start: dayBefore, end: 10, records: []costRecord{{dayBefore, 1, ""}, {5, 2, ""}}},
		costRun{project: "p", start: 0, end: 10, records: []costRecord{{5, 4, ""}}},
		costRun{project: "q", start: 0, end: 10, records: []costRecord{{5, 8, ""}}},
	)
	for _, c := range []struct {
		query          string
		total, perTask float64
	}{{"", 15, 5}, {"?project=p", 7, 3.5}} {
		days, rng := r.smallTasks(t, c.query)
		want := cost{CostByStep: stepCost{NoStep: c.total}, TotalCost: c.total}
		checkCost(t, c.query+" end day", days[label(0)].StatsSmallTaskCost, want)
		checkCost(t, c.query+" day before", days[label(1)].StatsSmallTaskCost, cost{})
		checkCost(t, c.query+" range", rng.StatsSmallTaskCost, want)
		if rng.CostPerTask == nil || *rng.CostPerTask != c.perTask {
			t.Errorf("%q: cost_per_task = %v, want %v", c.query, rng.CostPerTask, c.perTask)
		}
	}
	if _, rng := r.smallTasks(t, "?project=none"); rng.CostPerTask != nil {
		t.Errorf("cost_per_task with no task = %v, want absent", *rng.CostPerTask)
	}
}
