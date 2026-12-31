package smalltaskfill_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/spendstore"
)

// rollout builds the lines of one Codex rollout.
type rollout struct {
	id    string
	lines []string
	calls int
}

func codexID(n int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", n) }

func newRollout(n int, threadSource string) *rollout {
	r := &rollout{id: codexID(n)}
	return r.add(0, "session_meta", map[string]any{
		"id": r.id, "cwd": "/work/gx", "thread_source": threadSource, "cli_version": "0.177.4",
	})
}

func (r *rollout) add(seconds int, kind string, payload map[string]any) *rollout {
	data, err := json.Marshal(map[string]any{
		"timestamp": at(seconds).UTC().Format(time.RFC3339Nano), "type": kind, "payload": payload,
	})
	if err != nil {
		panic(err)
	}
	r.lines = append(r.lines, string(data))
	return r
}

func (r *rollout) item(seconds int, item map[string]any) *rollout {
	return r.add(seconds, "event_msg", map[string]any{"type": "item_completed", "item": item})
}

func (r *rollout) message(seconds int, role, text string) *rollout {
	kind := "input_text"
	if role == "assistant" {
		kind = "output_text"
	}
	return r.add(seconds, "response_item", map[string]any{
		"type": "message", "role": role, "content": []any{map[string]any{"type": kind, "text": text}},
	})
}

const skillRecord = "<skill>\n<name>gx-small-task</name>\n</skill>"

// skilled writes the three records Codex writes for a message that names the skill.
func (r *rollout) skilled(seconds int, text string) *rollout {
	r.message(seconds, "user", text)
	r.item(seconds, map[string]any{"type": "UserMessage", "content": []any{
		map[string]any{"type": "text", "text": text},
		map[string]any{"type": "skill", "name": "gx-small-task"},
	}})
	return r.message(seconds, "user", skillRecord)
}

func (r *rollout) call(seconds int) *rollout { return r.skilled(seconds, "$gx-small-task add a thing") }

func (r *rollout) toolCall(seconds int, commands ...string) string {
	r.calls++
	id := "c" + strconv.Itoa(r.calls)
	var input strings.Builder
	for _, c := range commands {
		quoted, err := json.Marshal(c)
		if err != nil {
			panic(err)
		}
		fmt.Fprintf(&input, "text(await tools.exec_command({cmd:%s,\"max_output_tokens\":1000}));\n", quoted)
	}
	r.add(seconds, "response_item", map[string]any{
		"type": "custom_tool_call", "name": "exec", "call_id": id, "input": input.String(),
	})
	return id
}

func (r *rollout) toolOutput(seconds int, id, output string) *rollout {
	result, err := json.Marshal(map[string]any{"chunk_id": "a", "wall_time_seconds": 1, "exit_code": 0, "output": output})
	if err != nil {
		panic(err)
	}
	return r.add(seconds, "response_item", map[string]any{
		"type": "custom_tool_call_output", "call_id": id, "output": []any{
			map[string]any{"type": "input_text", "text": "Script completed\nWall time 1.0 seconds\nOutput:\n"},
			map[string]any{"type": "input_text", "text": string(result)},
		},
	})
}

func (r *rollout) command(seconds int, script, output string, exit int) *rollout {
	status := "completed"
	if exit != 0 {
		status = "failed"
	}
	return r.item(seconds, map[string]any{
		"type": "CommandExecution", "command": []any{"/bin/zsh", "-lc", script},
		"status": status, "exit_code": exit, "aggregated_output": output,
	})
}

// sh is a tool call with its command item.
func (r *rollout) sh(seconds int, script, output string, exit int) *rollout {
	id := r.toolCall(seconds, script)
	return r.command(seconds+1, script, output, exit).toolOutput(seconds+1, id, "")
}

// bare is a tool call whose command left no item.
func (r *rollout) bare(seconds int, script, output string) *rollout {
	id := r.toolCall(seconds, script)
	return r.toolOutput(seconds+1, id, output)
}

func (r *rollout) turnEnd(seconds int) *rollout {
	return r.add(seconds, "event_msg", map[string]any{"type": "task_complete"})
}

func (f *fixture) codexPath(id string) string {
	return filepath.Join(f.home, ".codex", "sessions", "2026", "12", "26", "rollout-2026-12-26T10-00-00-"+id+".jsonl")
}

func (f *fixture) writeCodex(r *rollout) {
	f.t.Helper()
	path := f.codexPath(r.id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(r.lines, "\n")+"\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func TestSmallTaskFillCodexCalls(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	merge := func(r *rollout) *rollout { return r.sh(10, "gx merge task", mergedJSON, 0).turnEnd(30) }
	f.writeCodex(merge(newRollout(1, "user").skilled(0, "$gx-small-task")))
	f.writeCodex(merge(newRollout(2, "user").skilled(0, "please $gx-small-task add a thing")))
	f.writeCodex(merge(newRollout(3, "user").message(0, "user", skillRecord)))
	f.writeCodex(merge(newRollout(4, "subagent").call(0)))
	old := newRollout(5, "user").call(int(time.Date(2026, 12, 23, 23, 59, 0, 0, time.Local).Sub(base).Seconds()))
	f.writeCodex(merge(old))
	f.writeCodex(merge(newRollout(6, "user").call(0).
		sh(5, "gx agent progress start Grilling Merge --small-task merge --replace", "ok", 0)))
	f.writeCodex(merge(newRollout(7, "user").skilled(0, "$gx-small-tasks list")))
	// A later mention does not cut the run in two.
	f.writeCodex(newRollout(8, "user").call(0).skilled(5, "why did $gx-small-task do that?").
		sh(10, "gx merge task", mergedJSON, 0).turnEnd(30))

	f.fill(false)

	got := f.outcomes()
	want := map[string][]string{codexID(1): {"merged"}, codexID(8): {"merged"}}
	if len(got) != len(want) || !slices.Equal(got[codexID(1)], want[codexID(1)]) || !slices.Equal(got[codexID(8)], want[codexID(8)]) {
		t.Errorf("outcomes %v, want %v", got, want)
	}
}

func TestSmallTaskFillCodexOutcomes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	const conflicts = "{\n  \"status\": \"conflicts\"\n}"
	const failedUpdate = prURL + "\npull request update failed"
	cases := map[string]struct {
		want string
		add  func(r *rollout)
	}{
		"item merged": {"merged", func(r *rollout) { r.sh(10, "cd /work/task && gx merge task --json", mergedJSON, 0) }},
		"item pr":     {"pr", func(r *rollout) { r.sh(10, "gh pr create --fill", prURL+"\n", 0) }},
		"item stopped": {"stopped", func(r *rollout) {
			r.sh(10, "gx agent progress stop 'too big'", "ok", 0)
		}},
		"item piped failure": {"", func(r *rollout) { r.sh(10, "gx merge task | cat", conflicts, 0) }},
		"item pr exit 1":     {"pr", func(r *rollout) { r.sh(10, "gh pr create --fill", failedUpdate, 1) }},
		"call merged":        {"merged", func(r *rollout) { r.bare(10, "gx merge task --json", mergedJSON) }},
		"call pr":            {"pr", func(r *rollout) { r.bare(10, "git push origin task && gh pr create --fill", prURL+"\n") }},
		"call stopped":       {"stopped", func(r *rollout) { r.bare(10, `gx agent progress stop "too big"`, "ok") }},
		"call piped failure": {"", func(r *rollout) { r.bare(10, "gx merge task | cat", conflicts) }},
		"item beats the call": {"", func(r *rollout) {
			id := r.toolCall(10, "gx merge task")
			r.command(11, "gx merge task", conflicts, 1).toolOutput(11, id, "Fast-forward")
		}},
		"item after the output": {"merged", func(r *rollout) {
			id := r.toolCall(10, "gx merge task")
			r.toolOutput(11, id, "").command(20, "gx merge task", mergedJSON, 0)
		}},
		"one of two without item": {"merged", func(r *rollout) {
			id := r.toolCall(10, "gx check", "gx merge task")
			r.command(11, "gx check", "ok", 0).toolOutput(12, id, mergedJSON)
		}},
	}
	names := make([]string, 0, len(cases))
	for name := range cases {
		names = append(names, name)
	}
	slices.Sort(names)
	for i, name := range names {
		r := newRollout(i, "user").call(0)
		cases[name].add(r)
		f.writeCodex(r.turnEnd(30))
	}

	f.fill(false)

	got := f.outcomes()
	for i, name := range names {
		var want []string
		if o := cases[name].want; o != "" {
			want = []string{o}
		}
		if !slices.Equal(got[codexID(i)], want) {
			t.Errorf("%s: outcomes %v, want %v", name, got[codexID(i)], want)
		}
	}
}

func TestSmallTaskFillCodexValuesAndStretches(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	r := newRollout(1, "user").
		add(0, "event_msg", map[string]any{"type": "task_started"}).
		call(0).
		message(10, "assistant", "❓ **Q1 — Name?**\n\n➡️ a").
		turnEnd(15).
		add(20, "event_msg", map[string]any{"type": "task_started"}).
		message(20, "user", "a").
		sh(30, "gx worktrees add task --project gx --json", "{}", 0)
	r.add(40, "response_item", map[string]any{
		"type": "custom_tool_call", "name": "apply_patch", "call_id": "p1",
		"input": "*** Begin Patch\n*** Add File: /work/task/docs/plans/task.md\n+x\n*** End Patch",
	})
	r.add(70, "response_item", map[string]any{
		"type": "function_call", "name": "spawn_agent", "call_id": "s1", "arguments": `{"task_name":"build"}`,
	}).
		sh(80, "gx check --since main", "ok", 0).
		sh(90, "cd /work/task && gx merge task --json", mergedJSON, 0).
		sh(95, "gx agents link-worktree --clear", "", 0).
		message(97, "user", "<skill>\n<name>other</name>\n</skill>").
		turnEnd(100).
		message(200, "user", "thanks")
	f.writeCodex(r)
	if err := conversations.Save(f.conversationsDir(), conversations.Record{ID: r.id, ChatID: "chat-1", Dir: "/work/gx", Harness: "codex"}); err != nil {
		t.Fatal(err)
	}

	f.fill(false)

	runs := f.runs()
	if len(runs) != 1 {
		t.Fatalf("runs %+v", runs)
	}
	run := runs[0]
	if run.Project != "gx" || run.ChatID != "chat-1" || run.Harness != "codex" || run.Delivery != "merge" ||
		run.Outcome != "merged" || !run.Start.Equal(at(0)) || !run.End.Equal(at(100)) || !run.Measured || !run.EndReported {
		t.Errorf("run %+v", run)
	}
	seconds, questions, err := smalltaskmeasure.Measure(smalltaskmeasure.Transcripts{
		Codex: []string{f.codexPath(r.id)}, CodexHome: filepath.Join(f.home, ".codex"),
	}, at(0), at(100))
	if err != nil {
		t.Fatal(err)
	}
	if run.AgentSeconds == nil || run.Questions == nil || *run.AgentSeconds != *seconds || *run.Questions != *questions || *questions != 1 {
		t.Errorf("agent time %v questions %v, want %d and 1", run.AgentSeconds, run.Questions, *seconds)
	}
	want := []string{"Grilling 0-30", "Worktree 30-40", "Plan 40-70", "Build 70-80", "Check 80-90", "Merge 90-100"}
	if got := f.stretches(run.ID); !slices.Equal(got, want) {
		t.Errorf("stretches %q, want %q", got, want)
	}
}

// A message in the middle of a Codex turn only steers it.
func TestSmallTaskFillCodexSteeredTurn(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.writeCodex(newRollout(1, "user").
		add(0, "event_msg", map[string]any{"type": "task_started"}).
		call(0).
		sh(10, "gx merge task", mergedJSON, 0).
		message(20, "user", "also tidy up").
		message(30, "assistant", "Done.").
		turnEnd(40))

	f.fill(false)

	runs := f.runs()
	if len(runs) != 1 || !runs[0].End.Equal(at(40)) {
		t.Errorf("runs %+v, want one that ends at %v", runs, at(40))
	}
}

func (f *fixture) stretches(id string) []string {
	f.t.Helper()
	stretches, err := f.store().SmallTaskStretches(id)
	if err != nil {
		f.t.Fatal(err)
	}
	var got []string
	for _, s := range stretches {
		got = append(got, s.Step+" "+strconv.Itoa(int(s.From.Sub(base).Seconds()))+"-"+strconv.Itoa(int(s.To.Sub(base).Seconds())))
	}
	return got
}

func TestSmallTaskFillBothHarnesses(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.write("conv", delivered("gx merge a", mergedJSON))
	f.writeCodex(newRollout(1, "user").call(0).sh(10, "gh pr create --fill", prURL, 0).turnEnd(30))
	broken := f.codexPath(codexID(2)) + ".zst"
	if err := os.WriteFile(broken, []byte("not zstd"), 0o644); err != nil {
		t.Fatal(err)
	}

	f.fill(false)

	first := f.runs()
	got := f.outcomes()
	if len(first) != 2 || !slices.Equal(got["conv"], []string{"merged"}) || !slices.Equal(got[codexID(1)], []string{"pr"}) {
		t.Fatalf("outcomes %v", got)
	}
	if !strings.Contains(f.logs.String(), filepath.Base(broken)) {
		t.Errorf("log %q does not name the unreadable file", f.logs.String())
	}

	matches, err := filepath.Glob(filepath.Join(f.state, "small-task-*"))
	if err != nil || len(matches) != 1 {
		t.Fatalf("marker %v %v", matches, err)
	}
	if err := os.Remove(matches[0]); err != nil {
		t.Fatal(err)
	}
	f.fill(false)
	same := func(a, b spendstore.SmallTaskRun) bool {
		return a.ID == b.ID && a.End.Equal(b.End) && a.Outcome == b.Outcome
	}
	if again := f.runs(); !slices.EqualFunc(again, first, same) {
		t.Errorf("second fill: runs %+v, want %+v", again, first)
	}
}
