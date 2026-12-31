package smalltaskpass_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	wireprogress "github.com/elentok/gx/server/wire/progress"
	"github.com/elentok/gx/spendstore"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	os.Exit(m.Run())
}

type chat struct {
	h     *servertest.Harness
	ctx   context.Context
	evs   <-chan wire.Event
	id    string
	conv  string
	st    *spendstore.SmallTasks
	lines []string
}

// newChat keeps the pass's own ticks out of the way, so Once controls "the pass
// before".
func newChat(t *testing.T, opts ...func(*server.Config)) *chat {
	t.Helper()
	opts = append(opts, func(c *server.Config) { c.TokenPollInterval = time.Hour })
	h, ctx, evs, id, conv := servertest.StartFakeSession(t, opts...)
	c := &chat{h: h, ctx: ctx, evs: evs, id: id, conv: conv, st: openStore(t, h)}
	c.editMeta(t, map[string]any{"harness": "claude"})
	return c
}

func openStore(t *testing.T, h *servertest.Harness) *spendstore.SmallTasks {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(h.StateDir, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	return spendstore.SmallTasksOf(st)
}

func (c *chat) pass() { server.SmallTaskPassOf(c.h.Server).Once() }

// start declares a Small task list and returns its run's id.
func (c *chat) start(t *testing.T) string {
	t.Helper()
	res, err := c.h.Client.Sessions.StartProgress(c.ctx, wireprogress.ProgressStartRequest{
		ID: c.id, Steps: []string{"Build"}, Replace: true, ConversationID: c.conv, SmallTask: wireprogress.SmallTaskMerge,
	})
	if err != nil || res.Refused {
		t.Fatalf("start = %+v, %v", res, err)
	}
	runs := c.runs(t)
	return runs[len(runs)-1].ID
}

func (c *chat) finish(t *testing.T) {
	t.Helper()
	if res, err := c.h.Client.Sessions.FinishProgress(c.ctx, c.id); err != nil || res.Refused {
		t.Fatalf("finish = %+v, %v", res, err)
	}
}

func (c *chat) runs(t *testing.T) []spendstore.SmallTaskRun {
	t.Helper()
	runs, err := c.st.SmallTaskRuns()
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

func (c *chat) run(t *testing.T, id string) spendstore.SmallTaskRun {
	t.Helper()
	runs := c.runs(t)
	i := slices.IndexFunc(runs, func(r spendstore.SmallTaskRun) bool { return r.ID == id })
	if i < 0 {
		t.Fatalf("no run %s in %+v", id, runs)
	}
	return runs[i]
}

// editMeta sets fields of the chat's saved meta; a nil value removes one.
func (c *chat) editMeta(t *testing.T, fields map[string]any) {
	t.Helper()
	meta := servertest.ReadMeta(t, c.h, c.id)
	maps.Copy(meta, fields)
	maps.DeleteFunc(meta, func(_ string, v any) bool { return v == nil })
	data, err := json.Marshal(meta)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.h.SessionsDir, c.id, "meta.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (c *chat) setStatus(t *testing.T, state string) {
	t.Helper()
	c.editMeta(t, map[string]any{"status": wire.SessionStatus{State: state}})
}

func (c *chat) transcript() string {
	return filepath.Join(c.h.Env("CLAUDE_CONFIG_DIR"), "projects", "p", c.conv+".jsonl")
}

// write appends lines to the chat's transcript.
func (c *chat) write(t *testing.T, lines ...string) {
	t.Helper()
	c.lines = append(c.lines, lines...)
	servertest.WriteTranscript(t, c.transcript(), c.lines...)
}

func stamp(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }

func person(at time.Time) string {
	return fmt.Sprintf(`{"type":"user","uuid":"p","timestamp":%q,"message":{"content":"go"}}`, stamp(at))
}

func reply(at time.Time) string {
	return fmt.Sprintf(`{"type":"assistant","uuid":"a","timestamp":%q,"message":{"content":[{"type":"text","text":"ok"}]}}`, stamp(at))
}

func turnEnd(at time.Time) string {
	return fmt.Sprintf(`{"type":"system","subtype":"turn_duration","timestamp":%q,"durationMs":1}`, stamp(at))
}

func wantUnmeasured(t *testing.T, r spendstore.SmallTaskRun) {
	t.Helper()
	if r.Measured {
		t.Errorf("run = %+v, want it unmeasured", r)
	}
}

func wantMeasured(t *testing.T, r spendstore.SmallTaskRun, start, end time.Time) {
	t.Helper()
	if !r.Measured || !r.Start.Equal(start) || !r.End.Equal(end) {
		t.Errorf("run measured=%v %s to %s, want %s to %s", r.Measured,
			stamp(r.Start), stamp(r.End), stamp(start), stamp(end))
	}
}

func wantNoValues(t *testing.T, r spendstore.SmallTaskRun) {
	t.Helper()
	if r.AgentSeconds != nil || r.Questions != nil {
		t.Errorf("run = %+v, want no agent time and no question count", r)
	}
}

func TestPass_SavesTheAgentTimeAndQuestions(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	card := jsonLine(map[string]any{
		"type": "assistant", "uuid": "q", "timestamp": stamp(began.Add(20 * time.Second)),
		"message": map[string]any{"content": []any{map[string]any{"type": "text", "text": twoCards}}},
	})
	c.write(t, person(began), card)
	id := c.start(t)
	c.finish(t)
	c.write(t, turnEnd(time.Now().Add(time.Second)))
	c.pass()
	r := c.run(t, id)
	if r.AgentSeconds == nil || *r.AgentSeconds != 20 || r.Questions == nil || *r.Questions != 2 {
		t.Errorf("run = %+v, want 20 s of agent time and 2 questions", r)
	}
}

// One of the run's two conversations is gone, so what is left undercounts.
func TestPass_AGoneConversationLeavesTheValuesUnknown(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.finish(t)
	if err := c.st.AddSmallTaskConversation(id, "gone-conversation"); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	c.write(t, turnEnd(after.Add(time.Second)))
	c.pass()
	r := c.run(t, id)
	wantMeasured(t, r, began, after.Add(time.Second))
	wantNoValues(t, r)
}

// wantEnded checks the Stats page's totals of ended Small tasks.
func (c *chat) wantEnded(t *testing.T, delivered, stopped int) {
	t.Helper()
	stats, err := c.h.Client.Reads.Stats(c.ctx, 14, "", true)
	if err != nil {
		t.Fatal(err)
	}
	var d, s int
	for _, day := range stats.Throughput.SmallTasks.Days {
		d, s = d+day.Delivered, s+day.Stopped
	}
	if d != delivered || s != stopped {
		t.Errorf("stats = %d delivered, %d stopped, want %d, %d", d, s, delivered, stopped)
	}
}

func TestPass_ATurnEndLineMeasuresWhileStillWorking(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.finish(t)
	c.setStatus(t, wire.SessionWorking)
	after := time.Now()
	c.write(t, reply(after.Add(time.Second)))
	c.pass()
	wantUnmeasured(t, c.run(t, id))

	c.write(t, turnEnd(after.Add(2*time.Second)), reply(after.Add(3*time.Second)))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(2*time.Second))
	if convs, err := c.st.SmallTaskConversations(id); err != nil || !slices.Equal(convs, []string{c.conv}) {
		t.Errorf("conversations = %q, %v, want %q", convs, err, c.conv)
	}
	c.wantEnded(t, 1, 0)
}

func TestPass_ALaterPersonMessageEndsTheTurn(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.finish(t)
	c.setStatus(t, wire.SessionWorking)
	after := time.Now()
	c.write(t, reply(after.Add(time.Second)), person(after.Add(time.Hour)), turnEnd(after.Add(2*time.Hour)))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(time.Second))
}

// The exited chat keeps its list, so an open run of it stays open.
func TestPass_AnExitedSessionIsMeasuredFromWhatIsOnDisk(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	ended := c.start(t)
	c.finish(t)
	reported := c.run(t, ended).End
	open := c.start(t)
	c.write(t, reply(time.Now().Add(time.Second)))
	servertest.StopFakeSession(c.ctx, t, c.h, c.evs, c.id)
	c.pass()
	// The rest of the turn is the next list's.
	wantMeasured(t, c.run(t, ended), began, reported)
	if r := c.run(t, open); r.Outcome != "" || r.Measured {
		t.Errorf("open run of the exited chat = %+v, want it open", r)
	}
}

func TestPass_AnIdleSessionIsMeasuredOnceItsFileStopsGrowing(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.finish(t)
	c.setStatus(t, wire.SessionIdle)
	after := time.Now()
	c.write(t, reply(after.Add(time.Second)))
	c.pass()
	wantUnmeasured(t, c.run(t, id))
	c.write(t, reply(after.Add(2*time.Second)))
	c.pass()
	wantUnmeasured(t, c.run(t, id))
	c.pass()
	wantMeasured(t, c.run(t, id), began, after.Add(2*time.Second))
}

func TestPass_ARunWithNoReportEndsAtTheLastLineBeforeItsListWentAway(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.setStatus(t, wire.SessionIdle)
	c.pass()
	if r := c.run(t, id); r.Outcome != "" {
		t.Fatalf("run of an idle chat that keeps its list = %+v, want it open", r)
	}
	after := time.Now()
	c.write(t, reply(after), person(after.Add(time.Hour)))
	c.editMeta(t, map[string]any{"progress": nil})
	c.pass()
	r := c.run(t, id)
	if r.Outcome != spendstore.SmallTaskStopped {
		t.Errorf("outcome = %q, want %q", r.Outcome, spendstore.SmallTaskStopped)
	}
	wantMeasured(t, r, began, after)
	c.wantEnded(t, 0, 1)
}

func TestPass_AReplacedRunEndsBeforeTheNewRunsStart(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	first := c.start(t)
	worked := time.Now()
	c.write(t, reply(worked))
	asked := time.Now()
	c.write(t, person(asked))
	second := c.start(t)
	// Declared in the same turn as second, so no line is between their starts.
	third := c.start(t)
	c.write(t, turnEnd(time.Now().Add(time.Second)))
	c.pass()
	wantMeasured(t, c.run(t, first), began, worked)
	wantMeasured(t, c.run(t, second), asked, asked)
	if r := c.run(t, third); r.Outcome != "" || r.Measured {
		t.Errorf("newest run = %+v, want it open", r)
	}
}

func TestPass_ARestartBeforeThePassStillGivesOneMeasuredRun(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	began := time.Now().Add(-time.Minute)
	c.write(t, person(began))
	id := c.start(t)
	c.finish(t)
	after := time.Now()
	c.write(t, turnEnd(after.Add(time.Second)))
	c.h.Restart(t)
	c.pass()
	c.pass()
	if runs := c.runs(t); len(runs) != 1 {
		t.Fatalf("runs = %+v, want one", runs)
	}
	wantMeasured(t, c.run(t, id), began, after.Add(time.Second))
}

func TestPass_NoTranscriptKeepsTheReportTimesAndAReadErrorWaits(t *testing.T) {
	t.Parallel()
	c := newChat(t)
	id := c.start(t)
	c.finish(t)
	reported := c.run(t, id)
	// A directory in the transcript's place is a read error that repeats.
	if err := os.MkdirAll(c.transcript(), 0o755); err != nil {
		t.Fatal(err)
	}
	c.pass()
	wantUnmeasured(t, c.run(t, id))
	if err := os.Remove(c.transcript()); err != nil {
		t.Fatal(err)
	}
	c.pass()
	wantMeasured(t, c.run(t, id), reported.Start, reported.End)
	wantNoValues(t, c.run(t, id))
}

func TestPass_WaitsForTheMigrationsThenPassesAtEachInterval(t *testing.T) {
	t.Parallel()
	hold, entered, release := servertest.HeldMigration(t)
	h := servertest.Start(t, hold, func(c *server.Config) { c.TokenPollInterval = 10 * time.Millisecond })
	<-entered
	st := openStore(t, h)
	// A run on no list, which a pass ends.
	add := func(id string) {
		if err := st.AddSmallTaskRun(spendstore.SmallTaskRun{ID: id, Harness: "claude", Start: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	stopped := func(id string) bool {
		runs, err := st.SmallTaskRuns()
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(runs, func(r spendstore.SmallTaskRun) bool { return r.ID == id && r.Outcome != "" })
	}
	add("first")
	time.Sleep(200 * time.Millisecond)
	if stopped("first") {
		t.Fatal("a pass ran while migrations were running")
	}
	release()
	servertest.WaitFor(t, 5*time.Second, "a pass after the migrations end", func() bool { return stopped("first") })
	add("second")
	servertest.WaitFor(t, 5*time.Second, "a pass at the next interval", func() bool { return stopped("second") })
}
