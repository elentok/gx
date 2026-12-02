package chat

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/transcript"
)

func TestCodexChildPath_MissExpiresWhenTheTestClockMoves(t *testing.T) {
	t.Parallel()
	c := claudeChat(newFakeSource(), t.TempDir())
	c.cfg.TranscriptMissTTL = time.Minute
	now := time.Now()
	c.now = func() time.Time { return now }
	lookups := 0
	c.rolloutPath = func(string, string) (string, bool, error) { lookups++; return "", false, nil }

	c.codexChildPath("th", Meta{})
	c.codexChildPath("th", Meta{})
	if lookups != 1 {
		t.Fatalf("lookups inside the TTL = %d, want 1", lookups)
	}
	now = now.Add(2 * time.Minute)
	c.codexChildPath("th", Meta{})
	if lookups != 2 {
		t.Errorf("lookups after the TTL = %d, want 2", lookups)
	}
}

func TestRead_CodexSubagentRowsTakeDetailsFromTheChildRollout(t *testing.T) {
	t.Parallel()
	f := newCodexFixture(t)
	c := claudeChat(f.src, t.TempDir())
	c.cfg.TranscriptMissTTL = time.Minute
	lookups, parses := &atomic.Int32{}, &atomic.Int32{}
	c.rolloutPath = func(home, id string) (string, bool, error) {
		if id != testConv { // the parent's own rollout
			lookups.Add(1)
		}
		return codexsession.RolloutPathIn(home, id)
	}
	c.reads.codexChild = func(p string) (codexChild, error) {
		parses.Add(1)
		return readCodexChild(p)
	}
	f.srv = serveChat(t, f.src, c)

	ts := func(ago time.Duration) string { return time.Now().UTC().Add(-ago).Format(time.RFC3339Nano) }
	spawn := func(call, name string, ago time.Duration) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":%q,"arguments":"{\"task_name\":\"%s\"}"}}`, ts(ago), call, name)
	}
	started := func(call, thread string, ago time.Duration) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"item_completed","item":{"type":"SubAgentActivity","kind":"started","id":%q,"agent_thread_id":%q,"agent_path":"/root/x","model":"started-model"}}}`, ts(ago), call, thread)
	}
	writeLines(t, f.path,
		fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"cli_version":"0.150.0"}}`, ts(time.Minute)),
		fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"task_started"}}`, ts(55*time.Second)),
		spawn("c1", "has-file", 50*time.Second), started("c1", "th-file", 49*time.Second),
		spawn("c2", "no-file", 40*time.Second), started("c2", "th-none", 39*time.Second),
	)
	child := filepath.Join(f.src.codexHome, "sessions", "2026", "01", "01", "rollout-2026-01-01T10-00-00-th-file.jsonl")
	turn := `{"type":"turn_context","payload":{"model":"child-model"}}`
	count := func(total int) string {
		return fmt.Sprintf(`{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":%d}}}}`, total)
	}
	writeLines(t, child, turn, count(100))

	rows := func() map[string]wire.SessionTask {
		out := map[string]wire.SessionTask{}
		for _, r := range f.chat(t, "/v1/sessions/chat").Tasks {
			out[r.Label] = r
		}
		return out
	}
	got := rows()
	if r := got["has-file"]; r.Kind != "subagent" || r.Model != "child-model" || r.Tokens != 100 {
		t.Errorf("has-file = %+v, want child-model and 100 tokens", r)
	}
	if r := got["no-file"]; r.Model != "started-model" || r.Tokens != 0 {
		t.Errorf("no-file = %+v, want the started model and no tokens", r)
	}
	rows()
	if parses.Load() != 1 {
		t.Errorf("unchanged child parsed %d times, want 1", parses.Load())
	}
	if lookups.Load() != 2 {
		t.Errorf("path lookups = %d, want 2 (one per thread id)", lookups.Load())
	}
	writeLines(t, child, turn, count(100), count(900))
	if r := rows()["has-file"]; r.Tokens != 900 {
		t.Errorf("grown child: tokens = %d, want 900", r.Tokens)
	}
	if parses.Load() != 2 {
		t.Errorf("grown child parsed %d times in total, want 2", parses.Load())
	}
}

func TestRead_CodexSubagentRowTakesTheChildsCurrentCall(t *testing.T) {
	t.Parallel()
	// A second running subagent keeps the list shown after the first one ends.
	p := newCodexPage(t, time.Minute, fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":"c2","arguments":"{\"task_name\":\"other\"}"}}`, nowStamp()))
	parses := &atomic.Int32{}
	c := claudeChat(p.f.src, t.TempDir())
	c.reads.codexChild = func(path string) (codexChild, error) {
		parses.Add(1)
		return readCodexChild(path)
	}
	p.f.srv = serveChat(t, p.f.src, c)
	row := func() wire.SessionTask {
		rows := p.f.chat(t, "/v1/sessions/chat").Tasks
		if len(rows) != 2 || rows[0].Label != "rev" {
			t.Fatalf("rows = %+v, want rev first of two", rows)
		}
		return rows[0]
	}
	lines := append(codexChildLines(`null`, false)[:1], codexCallLine(1, "p", "parent-cmd"))

	writeLines(t, p.child, lines...)
	if got := row().CurrentCall; got != "" {
		t.Errorf("current call = %q, want none: the open call is inherited", got)
	}

	lines = append(lines, codexCallLine(3, "c1", "first-cmd"))
	writeLines(t, p.child, lines...)
	if got := row().CurrentCall; got != "first-cmd" {
		t.Errorf("current call = %q, want the child's", got)
	}
	row()
	if parses.Load() != 2 {
		t.Errorf("parses = %d, want 2: an unchanged child is parsed once", parses.Load())
	}

	lines = append(lines, codexCallLine(4, "c2", "second-cmd"))
	writeLines(t, p.child, lines...)
	if got := row().CurrentCall; got != "second-cmd" {
		t.Errorf("grown child: current call = %q, want the newest", got)
	}

	parent, err := os.ReadFile(p.f.path)
	if err != nil {
		t.Fatal(err)
	}
	writeLines(t, p.f.path, strings.TrimSuffix(string(parent), "\n"), completedEvent())
	if got := row(); !got.Finished || got.CurrentCall != "" {
		t.Errorf("ended row = %+v, want finished with no current call", got)
	}

	// A follow-up task reopens the child, though the parent's record has ended.
	lines = append(lines, fmt.Sprintf(`{"ordinal":5,"timestamp":%q,"type":"event_msg","payload":{"type":"task_started"}}`, nowStamp()), codexCallLine(6, "c3", "followup-cmd"))
	writeLines(t, p.child, lines...)
	if files, _, ok := runningSubagentFiles(c, "s1", ""); !ok || files[p.child].size == 0 {
		t.Errorf("watched = %+v, %v, want the reopened child", files, ok)
	}
	runs, _, err := c.SubagentRuns("s1")
	if err != nil || len(runs) != 2 || runs[0].Finished || runs[0].Record.CurrentCall != "followup-cmd" {
		t.Errorf("runs = %+v, %v, want the first one running again", runs, err)
	}
}

func spawnLine(call string) string {
	return fmt.Sprintf(`{"timestamp":%q,"type":"response_item","payload":{"type":"function_call","name":"spawn_agent","call_id":%q,"arguments":"{\"task_name\":\"other\"}"}}`, nowStamp(), call)
}

func TestRead_CodexSubagentCallsCarryTheirState(t *testing.T) {
	t.Parallel()
	p := newCodexPage(t, time.Minute, spawnLine("c2"), completedEvent())
	got := callStates(p.f.chat(t, "/v1/sessions/chat"))
	want := map[string]string{"c1": wire.SubagentCallFinished, "c2": wire.SubagentCallRunning}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}

	old := newCodexFixture(t)
	writeLines(t, old.path,
		fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{"cli_version":"0.140.0"}}`, nowStamp()),
		spawnLine("c1"))
	got = callStates(old.chat(t, "/v1/sessions/chat"))
	if want := map[string]string{"c1": wire.SubagentCallNoRecord}; !reflect.DeepEqual(got, want) {
		t.Errorf("old rollout states = %v, want %v", got, want)
	}
}

func TestArchive_SubagentCallsHaveNoRecord(t *testing.T) {
	t.Parallel()
	f := newCodexFixture(t)
	writeZstd(t, f.path, append(slices.Clone(archivedRollout), spawnLine("c1"))...)
	got := callStates(f.chat(t, "/v1/sessions/chat/archive"))
	if want := map[string]string{"c1": wire.SubagentCallNoRecord}; !reflect.DeepEqual(got, want) {
		t.Errorf("states = %v, want %v", got, want)
	}
}

func codexCallLine(ordinal int, call, cmd string) string {
	return fmt.Sprintf(`{"ordinal":%d,"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":%q,"arguments":"{\"cmd\":\"%s\"}"}}`, ordinal, call, cmd)
}

func TestCodexSubagent_ResolvesThroughThreadIDOnly(t *testing.T) {
	t.Parallel()
	c := claudeChat(newFakeSource(), t.TempDir())
	c.rolloutPath = func(_, id string) (string, bool, error) { return "/r/" + id, true, nil }
	ref, ok := c.codexSubagent(transcript.TaskRecord{CallID: "c1", ID: "th1"}, Meta{})
	if !ok || ref.Path != "/r/th1" || ref.AgentID != "th1" {
		t.Fatalf("ref = %+v, %v", ref, ok)
	}
	if _, ok := c.codexSubagent(transcript.TaskRecord{CallID: "c1"}, Meta{}); ok {
		t.Fatal("a call with no started event resolved")
	}
}
