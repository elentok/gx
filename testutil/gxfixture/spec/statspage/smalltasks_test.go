package statspage_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/spec/statspage"
)

type seededRun struct {
	spendstore.SmallTaskRun
	ago       int
	stretches []spendstore.SmallTaskStretch
	records   []spendstore.RootRecord
}

// seededRuns runs the scenario's StoreSeed and reads its Small task data back.
func seededRuns(t *testing.T) []seededRun {
	t.Helper()
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, time.Local)
	sc := statspage.Scenario(now)
	// A fixture's state folder does not exist yet when it is seeded.
	storeDir, stateDir := t.TempDir(), filepath.Join(t.TempDir(), "state")
	// The seed also stamps friction on ticket files, so they have to exist.
	for _, e := range sc.Epics {
		dir := filepath.Join(storeDir, e.Project, e.Name, "issues")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, tk := range e.Tickets {
			path := filepath.Join(dir, tk.ID+"-"+tk.Slug+".md")
			md := "---\nid: \"" + tk.ID + "\"\ntype: implement\nstatus: done\n---\n"
			if err := os.WriteFile(path, []byte(md), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := sc.StoreSeed(storeDir, stateDir); err != nil {
		t.Fatal(err)
	}
	st, err := spendstore.Open(filepath.Join(stateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	tasks := spendstore.SmallTasksOf(st)
	runs, err := tasks.SmallTaskRuns()
	if err != nil {
		t.Fatal(err)
	}
	var out []seededRun
	for _, r := range runs {
		s := seededRun{SmallTaskRun: r}
		s.ago = int(now.Truncate(24*time.Hour).Sub(r.End.Truncate(24*time.Hour)).Hours() / 24)
		if s.stretches, err = tasks.SmallTaskStretches(r.ID); err != nil {
			t.Fatal(err)
		}
		conversations, err := tasks.SmallTaskConversations(r.ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range conversations {
			records, err := st.RootRecords(c)
			if err != nil {
				t.Fatal(err)
			}
			for _, rec := range records {
				if !rec.At.Before(r.Start) && !rec.At.After(r.End) && rec.Dollars > 0 {
					s.records = append(s.records, rec)
				}
			}
		}
		out = append(out, s)
	}
	return out
}

func TestScenarioSeedsTheSmallTaskStates(t *testing.T) {
	old := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = old })
	runs := seededRuns(t)

	count := func(ok func(seededRun) bool) (n int) {
		for _, r := range runs {
			if ok(r) {
				n++
			}
		}
		return n
	}
	days := map[int]bool{}
	steps := map[string]bool{}
	subagent := map[string]bool{}
	for _, r := range runs {
		days[r.ago] = true
		for _, rec := range r.records {
			subagent[rec.Subagent] = true
			for _, s := range r.stretches {
				if r.ago == 2 && !rec.At.Before(s.From) && rec.At.Before(s.To) {
					steps[s.Step] = true
				}
			}
		}
	}

	for _, ago := range []int{0, 1, 2, 3, 4, 6} {
		if !days[ago] {
			t.Errorf("no task %d days ago", ago)
		}
	}
	if len(days) == 0 || days[5] {
		t.Errorf("task days = %v, want some and none 5 days ago", days)
	}
	if n := count(func(r seededRun) bool { return r.ago == 3 && r.AgentSeconds == nil }); n != 1 {
		t.Errorf("tasks without agent time 3 days ago = %d, want 1", n)
	}
	if n := count(func(r seededRun) bool { return r.Outcome == spendstore.SmallTaskStopped }); n != 1 {
		t.Errorf("stopped tasks = %d, want 1", n)
	}
	// A run with no stretch has no step for any of its cost.
	if n := count(func(r seededRun) bool { return len(r.stretches) == 0 && len(r.records) > 0 }); n != 1 {
		t.Errorf("tasks with cost in No step = %d, want 1", n)
	}
	if n := count(func(r seededRun) bool { return r.Questions != nil && *r.Questions > 0 }); n == 0 {
		t.Error("no task has a question count")
	}
	if len(steps) < 3 {
		t.Errorf("steps with cost 2 days ago = %v, want several", steps)
	}
	for _, want := range []string{spendstore.SubagentYes, spendstore.SubagentNo} {
		if !subagent[want] {
			t.Errorf("no spend with subagent %q", want)
		}
	}
}
