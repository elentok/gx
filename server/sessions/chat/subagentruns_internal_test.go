package chat

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/transcript"
)

func TestSubagentRuns_RunningAndEndedWithTheMainCurrentCall(t *testing.T) {
	t.Parallel()
	f := newSubagentFixture(t, `{"status":"completed"}`, "")
	now := time.Now().UTC().Truncate(time.Second)
	ts := func(ago time.Duration) string { return now.Add(-ago).Format(time.RFC3339) }
	spawn := func(id, label string, ago time.Duration) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":%q,"name":"Agent","input":{"description":%q,"prompt":"p"}}]}}`, ts(ago), id, label)
	}
	writeLines(t, f.path,
		spawn("a2", "writer 2", 3*time.Minute),
		fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":"a2","content":"ok"}]},"toolUseResult":{"status":"async_launched","agentId":"ag2","outputFile":"/x/tasks/"}}`, ts(3*time.Minute)),
		fmt.Sprintf(`{"type":"queue-operation","operation":"enqueue","timestamp":%q,"content":%q}`, ts(time.Minute),
			"<task-notification>\n<task-id>ag2</task-id>\n<status>failed</status>\n<summary>s</summary>\n</task-notification>"),
		fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":"u9","name":"Bash","input":{"command":"sleep 30","description":"wait"}}]}}`, ts(50*time.Second)),
		spawn("a1", "writer 1", 40*time.Second),
	)
	call := func(id, command string, ago time.Duration) string {
		return fmt.Sprintf(`{"isSidechain":true,"type":"assistant","timestamp":%q,"message":{"content":[{"type":"tool_use","id":%q,"name":"Bash","input":{"command":%q}}]}}`, ts(ago), id, command)
	}
	dir := filepath.Dir(f.file)
	writeLines(t, filepath.Join(dir, "agent-x.meta.json"), `{"toolUseId":"a1"}`)
	writeLines(t, filepath.Join(dir, "agent-x.jsonl"), call("t1", "ls /one", 30*time.Second))
	writeLines(t, filepath.Join(dir, "agent-ag2.jsonl"), call("t2", "ls /two", 2*time.Minute),
		`{"isSidechain":true,"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"x"}]}}`)

	runs, current, err := claudeChat(f.src, f.config).SubagentRuns("s1")
	if err != nil {
		t.Fatal(err)
	}
	type row struct {
		label, callID, currentCall, outcome string
		finished                            bool
		started, lastCall                   time.Duration
		// ended is zero for a run with no end time.
		ended time.Duration
	}
	var got []row
	for _, r := range runs {
		var ended time.Duration
		if !r.EndedAt.IsZero() {
			ended = now.Sub(r.EndedAt)
		}
		got = append(got, row{r.Record.Label, r.Record.CallID, r.Record.CurrentCall, r.Outcome, r.Finished,
			now.Sub(r.Record.StartedAt), now.Sub(r.Record.LastCallAt), ended})
	}
	want := []row{
		{"writer 2", "a2", "", transcript.TaskOutcomeFailure, true, 3 * time.Minute, 2 * time.Minute, time.Minute},
		{"writer 1", "a1", "ls /one", "", false, 40 * time.Second, 30 * time.Second, 0},
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("runs = %+v\nwant %+v", got, want)
	}
	// The newer Agent call is open too, but it is a run and not the current call.
	if current == nil || current.Label != "sleep 30" {
		t.Errorf("current = %+v", current)
	}
}

func TestSubagentRuns_CodexSessionWithNoRolloutHasNone(t *testing.T) {
	t.Parallel()
	f := newSubagentFixture(t, `{"status":"completed"}`, "")
	f.src.meta.Harness = "codex"
	runs, current, err := claudeChat(f.src, f.config).SubagentRuns("s1")
	if err != nil || runs != nil || current != nil {
		t.Fatalf("got %+v, %+v, %v", runs, current, err)
	}
}
