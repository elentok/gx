package smalltaskpass_test

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
)

var measureBase = time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)

func at(seconds int) time.Time { return measureBase.Add(time.Duration(seconds) * time.Second) }

const (
	twoCards = "❓ **Q1 — Name?**\n\n➡️ a\n\n❓ **Q2 — Colour?**\n\n➡️ b"
	planCard = "❓ **Q1 — Start the build with this plan?**\n\n➡️ Yes"
)

func jsonLine(v map[string]any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func claudeLine(kind, uuid string, seconds int, content any) string {
	return jsonLine(map[string]any{
		"type": kind, "uuid": uuid, "timestamp": stamp(at(seconds)),
		"message": map[string]any{"content": content},
	})
}

func said(uuid string, seconds int) string { return claudeLine("user", uuid, seconds, "go") }

func wrote(uuid string, seconds int, text string) string {
	return claudeLine("assistant", uuid, seconds, []any{map[string]any{"type": "text", "text": text}})
}

func toolUse(uuid string, seconds int, callID, name string, input any) string {
	return claudeLine("assistant", uuid, seconds, []any{map[string]any{
		"type": "tool_use", "id": callID, "name": name, "input": input,
	}})
}

func toolResultLine(uuid string, seconds int, callID string) string {
	return claudeLine("user", uuid, seconds, []any{map[string]any{"type": "tool_result", "tool_use_id": callID}})
}

var twoQuestions = map[string]any{"questions": []any{
	map[string]any{"question": "a?"}, map[string]any{"question": "b?"},
}}

func codexLineAt(seconds, ordinal int, kind string, payload map[string]any) string {
	return jsonLine(map[string]any{
		"timestamp": stamp(at(seconds)), "ordinal": ordinal, "type": kind, "payload": payload,
	})
}

func codexMeta(id, parent string) string {
	return codexLineAt(0, 0, "session_meta", map[string]any{"id": id, "parent_thread_id": parent})
}

func codexTurn(seconds, ordinal int, kind string) string {
	return codexLineAt(seconds, ordinal, "event_msg", map[string]any{"type": kind})
}

func codexSaid(seconds, ordinal int, role, text string) string {
	return codexLineAt(seconds, ordinal, "response_item", map[string]any{
		"type": "message", "role": role, "content": []any{map[string]any{"type": "output_text", "text": text}},
	})
}

func codexAsk(seconds, ordinal int, callID string) string {
	args, _ := json.Marshal(twoQuestions)
	return codexLineAt(seconds, ordinal, "response_item", map[string]any{
		"type": "function_call", "name": "request_user_input", "call_id": callID, "arguments": string(args),
	})
}

func codexAnswer(seconds, ordinal int, callID string) string {
	return codexLineAt(seconds, ordinal, "response_item", map[string]any{
		"type": "function_call_output", "call_id": callID, "output": "a",
	})
}

func wantValues(t *testing.T, tr smalltaskmeasure.Transcripts, from, to int, seconds, questions int64) {
	t.Helper()
	gotSeconds, gotQuestions, err := smalltaskmeasure.Measure(tr, at(from), at(to))
	if err != nil {
		t.Fatal(err)
	}
	if gotSeconds == nil || gotQuestions == nil {
		t.Fatalf("Measure = %v, %v, want %d, %d", gotSeconds, gotQuestions, seconds, questions)
	}
	if *gotSeconds != seconds || *gotQuestions != questions {
		t.Errorf("Measure = %d s, %d questions, want %d s, %d", *gotSeconds, *gotQuestions, seconds, questions)
	}
}

func TestMeasure_Claude(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	main := filepath.Join(dir, "main.jsonl")
	// Works 0-20, waits 20-500 for the dialog's answer, works 500-530, waits to
	// 1000, works 1000-1010.
	servertest.WriteTranscript(t, main,
		said("u1", 0),
		wrote("a1", 10, twoCards),
		toolUse("a2", 20, "call1", "AskUserQuestion", twoQuestions),
		toolResultLine("u2", 500, "call1"),
		wrote("a3", 530, planCard),
		said("u3", 1000),
		wrote("a4", 1010, "done"),
	)
	// Parallel to the main agent until 20, then on its own.
	servertest.WriteTranscript(t, filepath.Join(dir, "main", "subagents", "agent-x.jsonl"),
		said("s1", 5), wrote("s2", 60, "found"),
	)
	// A second conversation repeats the first messages of the chat.
	copied := filepath.Join(dir, "copy.jsonl")
	servertest.WriteTranscript(t, copied,
		said("u1", 0),
		wrote("a1", 10, twoCards),
		toolUse("a2", 20, "call1", "AskUserQuestion", twoQuestions),
	)
	tr := smalltaskmeasure.Transcripts{Claude: []string{main, copied}}

	// 0-60 by either agent, 500-530 and 1000-1010.
	wantValues(t, tr, 0, 2000, 100, 5)
	// Cut inside the run: 15-60 and 500-520, with the dialog but no card.
	wantValues(t, tr, 15, 520, 65, 2)
}

func TestMeasure_Codex(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	rolloutPath := func(id string) string {
		return filepath.Join(home, "sessions", fmt.Sprintf("rollout-%s.jsonl", id))
	}
	// Works 0-20, waits for the answer to 500, works to 530, waits to 1000,
	// works to 1010.
	shared := []string{
		codexTurn(0, 1, "task_started"),
		codexSaid(10, 2, "assistant", twoCards),
		codexAsk(20, 3, "call1"),
	}
	servertest.WriteTranscript(t, rolloutPath("root"), append([]string{codexMeta("root", "")}, append(shared,
		codexAnswer(500, 4, "call1"),
		codexSaid(530, 5, "assistant", planCard),
		codexTurn(1000, 6, "task_started"),
		codexSaid(1010, 7, "assistant", "done"),
	)...)...)
	servertest.WriteTranscript(t, rolloutPath("child"),
		codexMeta("child", "root"), codexTurn(5, 1, "task_started"), codexSaid(60, 2, "assistant", "found"),
	)
	servertest.WriteTranscript(t, rolloutPath("copy"), append([]string{codexMeta("copy", "")}, shared...)...)
	tr := smalltaskmeasure.Transcripts{Codex: []string{rolloutPath("root"), rolloutPath("copy")}, CodexHome: home}

	wantValues(t, tr, 0, 2000, 100, 5)
	wantValues(t, tr, 15, 520, 65, 2)
}

func TestMeasure_AGoneTranscriptLeavesBothUnknown(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	kept := filepath.Join(dir, "kept.jsonl")
	servertest.WriteTranscript(t, kept, said("u1", 0), wrote("a1", 10, "ok"))
	wantValues(t, smalltaskmeasure.Transcripts{Claude: []string{kept}}, 0, 100, 10, 0)

	gone := filepath.Join(dir, "gone.jsonl")
	for name, tr := range map[string]smalltaskmeasure.Transcripts{
		"claude": {Claude: []string{kept, gone}},
		"codex":  {Codex: []string{gone}, CodexHome: dir},
		"none":   {},
	} {
		seconds, questions, err := smalltaskmeasure.Measure(tr, at(0), at(100))
		if err != nil || seconds != nil || questions != nil {
			t.Errorf("%s: Measure = %v, %v, %v, want both unknown", name, seconds, questions, err)
		}
	}
}
