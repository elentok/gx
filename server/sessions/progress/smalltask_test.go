package progress_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/spendstore"
)

func (c chat) store(t *testing.T) *spendstore.SmallTasks {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(c.h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return spendstore.SmallTasksOf(st)
}

// lastRun is the newest run row, which must be the one the chat's list names.
func (c chat) lastRun(t *testing.T, st *spendstore.SmallTasks) spendstore.SmallTaskRun {
	t.Helper()
	list := c.list(t, c.id)
	if list == nil || list.RunID == "" {
		t.Fatalf("list = %+v, want one with a run id", list)
	}
	runs, err := st.SmallTaskRuns()
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) == 0 || runs[len(runs)-1].ID != list.RunID {
		t.Fatalf("runs = %+v, want the newest to be %s", runs, list.RunID)
	}
	return runs[len(runs)-1]
}

func TestProgress_SmallTaskRun(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)

	// A list with no flag makes no run, whatever its step names say.
	c.run(t, "start", "Grilling", "Merge")
	c.run(t, "finish")
	if runs, err := st.SmallTaskRuns(); err != nil || len(runs) != 0 || c.list(t, c.id).RunID != "" {
		t.Errorf("runs with no flag = %+v, %v; want no run and no run id", runs, err)
	}

	for name, tc := range map[string]struct {
		delivery string
		end      []string
		outcome  string
	}{
		"merge finished": {"merge", []string{"finish"}, "merged"},
		"pr finished":    {"pr", []string{"finish"}, "pr"},
		"stopped":        {"merge", []string{"stop", "too big"}, "stopped"},
	} {
		before := time.Now()
		c.run(t, "start", "Build", "--small-task", tc.delivery, "--replace")
		open := c.lastRun(t, st)
		if open.Project != c.info(t).Project || open.ChatID == "" || open.Harness != c.info(t).Harness ||
			open.Start.Before(before) || !open.End.IsZero() || open.Outcome != "" {
			t.Errorf("%s: open run = %+v, want project, chat id, harness, start and no end", name, open)
		}

		c.run(t, "step", "Build")
		ending := time.Now()
		c.run(t, tc.end...)
		got := c.lastRun(t, st)
		if got.Outcome != tc.outcome || got.End.Before(ending) || got.AgentSeconds != nil || got.Questions != nil || got.Measured {
			t.Errorf("%s: ended run = %+v, want %s, ended now and nothing measured", name, got, tc.outcome)
		}
		if convs, err := st.SmallTaskConversations(got.ID); err != nil || len(convs) == 0 {
			t.Errorf("%s: conversations = %q, %v; want the chat's", name, convs, err)
		}
	}
}

func (c chat) info(t *testing.T) wire.SessionInfo {
	t.Helper()
	all, err := c.h.Client.Sessions.List(c.ctx)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(all, func(s wire.SessionInfo) bool { return s.ID == c.id })
	if i < 0 {
		t.Fatalf("no session %s in %+v", c.id, all)
	}
	return all[i]
}

// stretches lists the run's stretches as "step:open" or "step:closed".
func stretches(t *testing.T, st *spendstore.SmallTasks, runID string) []string {
	t.Helper()
	all, err := st.SmallTaskStretches(runID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, s := range all {
		state := "closed"
		if s.To.IsZero() {
			state = "open"
		}
		out = append(out, s.Step+":"+state)
	}
	return out
}

func wantStretches(t *testing.T, st *spendstore.SmallTasks, runID string, want ...string) {
	t.Helper()
	if got := stretches(t, st, runID); !slices.Equal(got, want) {
		t.Errorf("stretches = %q, want %q", got, want)
	}
}

// startRun declares a Small task list and returns its open run.
func (c chat) startRun(t *testing.T, st *spendstore.SmallTasks, steps ...string) spendstore.SmallTaskRun {
	t.Helper()
	c.run(t, append(append([]string{"start"}, steps...), "--small-task", "merge", "--replace")...)
	return c.lastRun(t, st)
}

// findRun reads a run that the chat's list may no longer name.
func findRun(t *testing.T, st *spendstore.SmallTasks, id string) spendstore.SmallTaskRun {
	t.Helper()
	runs, err := st.SmallTaskRuns()
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(runs, func(r spendstore.SmallTaskRun) bool { return r.ID == id })
	if i < 0 {
		t.Fatalf("runs = %+v, want %s", runs, id)
	}
	return runs[i]
}

func TestProgress_SmallTaskStretches(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)
	run := c.startRun(t, st, "Read", "Build", "Check", "Merge")

	c.run(t, "skip", "Read")
	wantStretches(t, st, run.ID)
	c.run(t, "step", "Build")
	c.run(t, "step", "Build", "--detail", "again")
	wantStretches(t, st, run.ID, "Build:open")
	c.run(t, "skip", "Build")
	wantStretches(t, st, run.ID, "Build:open")
	c.run(t, "step", "Check")
	c.run(t, "step", "Build")
	wantStretches(t, st, run.ID, "Build:closed", "Check:closed", "Build:open")

	stopping := time.Now()
	c.run(t, "stop", "stuck")
	stopped := time.Now()
	wantStretches(t, st, run.ID, "Build:closed", "Check:closed", "Build:closed")
	c.run(t, "step", "Build")
	all, err := st.SmallTaskStretches(run.ID)
	if err != nil || len(all) != 4 {
		t.Fatalf("stretches = %+v, %v; want four", all, err)
	}
	if all[2].To.Before(stopping) || all[2].To.After(stopped) || all[3].From.Before(stopped) {
		t.Errorf("stretches = %+v, want the stopped time in no stretch", all)
	}
	for i := 1; i < 3; i++ {
		if !all[i].From.Equal(all[i-1].To) {
			t.Errorf("stretches = %+v, want each to start where the one before ends", all)
		}
	}

	c.run(t, "finish")
	wantStretches(t, st, run.ID, "Build:closed", "Check:closed", "Build:closed", "Build:closed")
}

func TestProgress_SmallTaskStopThenFinishAndReopen(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)
	run := c.startRun(t, st, "Build")
	c.run(t, "step", "Build")
	c.run(t, "stop", "stuck")
	stopped := c.lastRun(t, st)

	c.run(t, "finish")
	if got := c.lastRun(t, st); got.Outcome != spendstore.SmallTaskStopped || !got.End.Equal(stopped.End) {
		t.Errorf("run after finish on a stopped list = %+v, want %+v", got, stopped)
	}

	db, err := sql.Open("sqlite", filepath.Join(c.h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`UPDATE small_task_run SET measured = 1, agent_seconds = 5, questions = 2 WHERE id = ?`, run.ID); err != nil {
		t.Fatal(err)
	}
	c.run(t, "step", "Build")
	got := c.lastRun(t, st)
	if got.ID != run.ID || got.Outcome != "" || !got.End.IsZero() || got.Measured || got.AgentSeconds != nil || got.Questions != nil {
		t.Errorf("run after step = %+v, want the same run open and unmeasured", got)
	}
}

func TestProgress_SmallTaskDeliveredRunIsFinal(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)
	run := c.startRun(t, st, "Build", "Merge")
	c.run(t, "step", "Build")
	c.run(t, "finish")
	done, was := c.lastRun(t, st), stretches(t, st, run.ID)

	for _, report := range [][]string{{"step", "Merge"}, {"stop", "stuck"}, {"finish"}} {
		c.run(t, report...)
		if got := c.lastRun(t, st); got.Outcome != done.Outcome || !got.End.Equal(done.End) {
			t.Errorf("run after %q = %+v, want %+v", report, got, done)
		}
		wantStretches(t, st, run.ID, was...)
	}
}

// Each of these takes the list off the chat or gives it a new one.
func TestProgress_SmallTaskReplacedOrRemoved(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)
	for name, end := range map[string]func(*testing.T){
		"new list": func(t *testing.T) { c.run(t, "start", "Other", "--replace") },
		"new run":  func(t *testing.T) { c.run(t, "start", "Other", "--small-task", "pr", "--replace") },
		"removed":  c.removeList,
	} {
		run := c.startRun(t, st, "Build")
		c.run(t, "step", "Build")
		ending := time.Now()
		end(t)
		if got := findRun(t, st, run.ID); got.Outcome != spendstore.SmallTaskStopped || got.End.Before(ending) {
			t.Errorf("%s: open run = %+v, want stopped now", name, got)
		}
		wantStretches(t, st, run.ID, "Build:closed")

		ended := c.startRun(t, st, "Build")
		c.run(t, "finish")
		done := findRun(t, st, ended.ID)
		end(t)
		if got := findRun(t, st, ended.ID); got.Outcome != done.Outcome || !got.End.Equal(done.End) {
			t.Errorf("%s: ended run = %+v, want %+v", name, got, done)
		}
	}
}

func TestProgress_SmallTaskHowItEnded(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)

	for _, end := range [][]string{{"finish"}, {"stop", "too big"}} {
		run := c.startRun(t, st, "Build")
		c.run(t, end...)
		c.run(t, "start", "Other", "--small-task", "pr", "--replace")
		if got := findRun(t, st, run.ID); !got.EndReported || got.ReplacedBy != "" {
			t.Errorf("%s then replaced: run = %+v, want a reported end", end[0], got)
		}
	}

	old := c.startRun(t, st, "Build")
	next := c.startRun(t, st, "Build")
	if got := findRun(t, st, old.ID); got.EndReported || got.ReplacedBy != next.ID {
		t.Errorf("replaced: run = %+v, want replaced by %s", got, next.ID)
	}
	c.removeList(t)
	if got := findRun(t, st, next.ID); got.EndReported || got.ReplacedBy != "" {
		t.Errorf("removed: run = %+v, want no report and no successor", got)
	}
}

func TestProgress_SmallTaskEndNotBeforeStart(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)
	start := time.Now().Add(time.Hour)
	if err := st.AddSmallTaskRun(spendstore.SmallTaskRun{ID: "later", Delivery: "merge", Start: start}); err != nil {
		t.Fatal(err)
	}
	c.run(t, "start", "Build")
	c.editMeta(t, func(m map[string]any) { m["progress"].(map[string]any)["run_id"] = "later" })

	c.run(t, "start", "Other", "--replace")

	if got := findRun(t, st, "later"); !got.End.Equal(time.Unix(0, start.UnixNano())) {
		t.Errorf("run = %+v, want its end at its start %s", got, start)
	}
}

// Each report adds the conversation the chat is in then.
func TestProgress_SmallTaskSavesEveryConversation(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	st := c.store(t)
	c.run(t, "start", "Build", "--small-task", "pr")
	first := c.lastRun(t, st)
	c.editMeta(t, func(m map[string]any) { m["conversation_id"] = "conv-later" })
	c.run(t, "step", "Build")

	convs, err := st.SmallTaskConversations(first.ID)
	if err != nil || len(convs) != 2 || !slices.Contains(convs, "conv-later") {
		t.Errorf("conversations = %q, %v; want the first one and conv-later", convs, err)
	}
}

func TestProgress_SmallTaskBadValue(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	for _, value := range []string{"", "squash"} {
		out, err := cli(c.client, c.id, nil, "start", "Build", "--small-task="+value)
		if err == nil || !strings.Contains(err.Error(), "--small-task is merge or pr") {
			t.Errorf("start --small-task=%q = %q, %v; want a usage error", value, out, err)
		}
	}
	res, err := c.h.Client.Sessions.StartProgress(c.ctx, wireprogress.ProgressStartRequest{
		ID: c.id, Steps: []string{"Build"}, SmallTask: "squash",
	})
	if err != nil || !res.Refused || res.Reason != wire.ReasonSessionBadRequest {
		t.Errorf("server start = %+v, %v; want a bad request", res, err)
	}
	if list := c.list(t, c.id); list != nil {
		t.Errorf("list = %+v, want none", list)
	}
}

func TestProgress_SmallTaskStoreFailureKeepsTheReport(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	// A folder where the file goes: every open of the store fails.
	if err := os.Mkdir(filepath.Join(c.h.StateDir, spendstore.FileName), 0o700); err != nil {
		t.Fatalf("spend.db already exists: %v", err)
	}
	c.run(t, "start", "Build", "--small-task", "merge")
	c.run(t, "finish")
	c.wantSteps(t, "Build:done")
	log, err := os.ReadFile(server.LogPath(c.h.StateDir))
	if err != nil || !strings.Contains(string(log), "small task run not saved") {
		t.Errorf("server log = %s, %v; want the failed write", log, err)
	}
}
