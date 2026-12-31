package smalltasks_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
)

// measured is a run that ended n days ago after elapsed. A nil agent or
// questions is stored as NULL.
type measured struct {
	ended            int // days ago
	outcome          string
	elapsed          time.Duration
	agent, questions any
}

func serveMeasured(t *testing.T, runs ...measured) rig {
	t.Helper()
	r := serve(t)
	db, err := sql.Open("sqlite", filepath.Join(r.h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for i, m := range runs {
		end := at(m.ended).Add(time.Hour)
		if _, err := db.Exec(`INSERT INTO small_task_run(id, project, chat_id, harness, delivery,
			started_at, ended_at, outcome, agent_seconds, questions)
			VALUES (?, 'p', '', '', 'merge', ?, ?, ?, ?, ?)`,
			fmt.Sprint("run-", i), end.Add(-m.elapsed).UnixNano(), end.UnixNano(), m.outcome,
			m.agent, m.questions); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

// values is the value fields of the named days and of the range, as sent, so an
// absent field and a 0 differ.
func (r rig) values(t *testing.T, days ...string) []map[string]any {
	t.Helper()
	code, body := r.get(t, "")
	if code != http.StatusOK {
		t.Fatalf("GET /v1/stats = %d: %s", code, body)
	}
	var s struct {
		Days       []string `json:"days"`
		Throughput struct {
			SmallTasks struct {
				Days  []map[string]any `json:"days"`
				Range map[string]any   `json:"range"`
			} `json:"small_tasks"`
		} `json:"throughput"`
	}
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	st := s.Throughput.SmallTasks
	var out []map[string]any
	for _, day := range days {
		for i, d := range s.Days {
			if d == day {
				out = append(out, st.Days[i])
			}
		}
	}
	out = append(out, st.Range)
	for _, m := range out {
		delete(m, "delivered")
		delete(m, "stopped")
		delete(m, "no_data")
		for _, cost := range []string{"cost_by_step", "total_cost", "subagent_cost", "cost_per_task"} {
			delete(m, cost)
		}
	}
	return out
}

func checkValues(t *testing.T, got []map[string]any, want ...string) {
	t.Helper()
	for i, w := range want {
		b, err := json.Marshal(got[i])
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != w {
			t.Errorf("values[%d] = %s, want %s", i, b, w)
		}
	}
}

func TestSmallTask_StatsReportMediansAndQuestionsOverEveryEndedRun(t *testing.T) {
	t.Parallel()
	const merged = spendstore.SmallTaskMerged
	s := time.Second
	r := serveMeasured(t,
		// An odd count, with a stopped run in the middle.
		measured{1, merged, 10 * s, 1, 0},
		measured{1, stopped, 20 * s, 2, 0},
		measured{1, merged, 90 * s, 9, 9},
		// An even count of elapsed times, and runs missing a stored value.
		measured{0, merged, 100 * s, 40, nil},
		measured{0, merged, 200 * s, nil, 1},
		measured{0, merged, 300 * s, 50, 2},
		measured{0, stopped, 400 * s, 60, nil},
	)
	// The range's medians and average are not those of the two day values.
	checkValues(t, r.values(t, label(1), label(0)),
		`{"agent_seconds":2,"elapsed_seconds":20,"questions":3,"without_agent_time":0}`,
		`{"agent_seconds":50,"elapsed_seconds":250,"questions":1.5,"without_agent_time":1}`,
		`{"agent_seconds":24.5,"elapsed_seconds":100,"questions":2.4,"questions_total":12}`,
	)
}

func TestSmallTask_StatsLeaveOutUnknownValuesAndKeepARealZero(t *testing.T) {
	t.Parallel()
	const merged = spendstore.SmallTaskMerged
	r := serveMeasured(t,
		measured{1, merged, 0, 0, 0},
		measured{0, stopped, time.Minute, nil, nil},
	)
	checkValues(t, r.values(t, label(1), label(0), label(2)),
		`{"agent_seconds":0,"elapsed_seconds":0,"questions":0,"without_agent_time":0}`,
		`{"elapsed_seconds":60,"without_agent_time":1}`,
		`{"without_agent_time":0}`,
		`{"agent_seconds":0,"elapsed_seconds":30,"questions":0,"questions_total":0}`,
	)
}
