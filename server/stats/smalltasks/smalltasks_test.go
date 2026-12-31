package smalltasks_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/spendstore"
)

const stopped = spendstore.SmallTaskStopped

// at is half past midnight, n days ago: a time whose UTC day is the day before.
func at(n int) time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day()-n, 0, 30, 0, 0, time.Local)
}

func label(n int) string { return at(n).Format(limits.StatsDayLayout) }

// run is one stored run. An empty outcome leaves it open.
type run struct {
	project, outcome string
	started, ended   int // days ago
}

type rig struct {
	h    *servertest.Harness
	base string
}

func serve(t *testing.T, runs ...run) rig {
	t.Helper()
	h, base := rigs.StartEpicDetail(t, func(string) {})
	err := spendstore.WithSmallTasks(h.StateDir, func(s *spendstore.SmallTasks) error {
		for i, r := range runs {
			id := fmt.Sprint("run-", i)
			delivery := "merge"
			if r.outcome == spendstore.SmallTaskPR {
				delivery = "pr"
			}
			// The server's pass stops an open run that no session lists, so
			// the session is saved before the run.
			if r.outcome == "" {
				meta := map[string]any{"id": id, "progress": wireprogress.ProgressList{RunID: id}}
				servertest.WriteMeta(t, h, id, meta)
			}
			if err := s.AddSmallTaskRun(spendstore.SmallTaskRun{ID: id, Project: r.project, Delivery: delivery, Start: at(r.started)}); err != nil {
				return err
			}
			var err error
			switch r.outcome {
			case "":
			case stopped:
				err = s.StopSmallTaskRun(id, at(r.ended))
			default:
				err = s.FinishSmallTaskRun(id, at(r.ended))
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return rig{h, base}
}

func (r rig) get(t *testing.T, query string) (int, string) {
	t.Helper()
	return servertest.WebDo(t, r.h, http.MethodGet, r.base+"/v1/stats"+query)
}

// counts is the non-empty days, the range sums and the first day with data.
type counts struct {
	days      map[string]statspage.StatsSmallTaskCount
	rng       statspage.StatsSmallTaskCount
	firstData string // "" when every day is no_data
}

func (r rig) counts(t *testing.T, query string) counts {
	t.Helper()
	code, body := r.get(t, query)
	if code != http.StatusOK {
		t.Fatalf("GET /v1/stats%s = %d: %s", query, code, body)
	}
	var s statspage.Stats
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	st := s.Throughput.SmallTasks
	if len(st.Days) != len(s.Days) {
		t.Fatalf("small_tasks has %d days, want %d", len(st.Days), len(s.Days))
	}
	out := counts{days: map[string]statspage.StatsSmallTaskCount{}, rng: st.Range.StatsSmallTaskCount}
	first := slices.IndexFunc(st.Days, func(d statspage.StatsSmallTaskDay) bool { return !d.NoData })
	if first >= 0 {
		out.firstData = s.Days[first]
	}
	for i, d := range st.Days {
		if first >= 0 && i >= first && d.NoData {
			t.Fatalf("day %s is no_data after %s", s.Days[i], out.firstData)
		}
		if d.StatsSmallTaskCount != (statspage.StatsSmallTaskCount{}) {
			out.days[s.Days[i]] = d.StatsSmallTaskCount
		}
	}
	return out
}

func check(t *testing.T, query string, got, want counts) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%q: small tasks = %v, want %v", query, got, want)
	}
}

type n = statspage.StatsSmallTaskCount

func TestSmallTask_StatsCountEndedRunsPerLocalDayUnderTheFilters(t *testing.T) {
	t.Parallel()
	r := serve(t,
		run{"p", spendstore.SmallTaskMerged, 1, 1},
		run{"p", spendstore.SmallTaskPR, 2, 1},
		run{"p", stopped, 1, 1},
		run{"p", "", 0, 0},
		run{"q", spendstore.SmallTaskMerged, 0, 0},
		run{"p", stopped, 20, 20},
		run{"q", spendstore.SmallTaskPR, 60, 60},
	)
	// The oldest run is 60 days old, before the 14 and 30 day windows.
	first14 := limits.NewStatsWindow(14, time.Now()).Labels()[0]
	for _, c := range []struct {
		query string
		want  counts
	}{
		{"", counts{map[string]n{label(1): {Delivered: 2, Stopped: 1}, label(0): {Delivered: 1}}, n{Delivered: 3, Stopped: 1}, first14}},
		{"?project=p", counts{map[string]n{label(1): {Delivered: 2, Stopped: 1}}, n{Delivered: 2, Stopped: 1}, first14}},
		{"?range=30", counts{map[string]n{label(20): {Stopped: 1}, label(1): {Delivered: 2, Stopped: 1}, label(0): {Delivered: 1}}, n{Delivered: 3, Stopped: 2}, label(29)}},
		{"?range=90&project=p", counts{map[string]n{label(20): {Stopped: 1}, label(1): {Delivered: 2, Stopped: 1}}, n{Delivered: 2, Stopped: 2}, label(60)}},
	} {
		check(t, c.query, r.counts(t, c.query), c.want)
	}
}

func TestSmallTask_DaysBeforeTheOldestRunHaveNoData(t *testing.T) {
	t.Parallel()
	none := counts{days: map[string]n{}}
	check(t, "no runs", serve(t).counts(t, "?range=30"), none)
	// An open run counts nowhere, but its start is where the data begins.
	open := serve(t, run{project: "q", started: 3})
	want := counts{days: map[string]n{}, firstData: label(3)}
	check(t, "open run", open.counts(t, "?range=30&project=p"), want)
}

func TestSmallTask_AFailedRunReadFailsTheStatsRequest(t *testing.T) {
	t.Parallel()
	r := serve(t, run{project: "p"})
	// Only the run read can fail on this row, not the token spend read.
	db, err := sql.Open("sqlite", filepath.Join(r.h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE small_task_run SET started_at = 'broken'`); err != nil {
		t.Fatal(err)
	}
	if code, body := r.get(t, ""); code != http.StatusInternalServerError {
		t.Errorf("GET /v1/stats = %d, want 500: %.200s", code, body)
	}
}
