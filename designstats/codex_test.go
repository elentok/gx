package designstats_test

import (
	"maps"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets/schema"
	"github.com/klauspost/compress/zstd"
)

// Each seeded Codex request has the same usage, 200 of its input cached.
const (
	codexTokens = 1000 + 100
	codexCost   = (800*2 + 200*0.10 + 100*10) / 1_000_000.0
)

const designCwd = "/code/demo/shiny-design"

func codexLine(sec int, kind string, payload line) line {
	return line{"timestamp": stamp(sec), "type": kind, "payload": payload}
}

func meta(id, cwd string, extra line) line {
	payload := line{"id": id, "cwd": cwd}
	maps.Copy(payload, extra)
	return codexLine(0, "session_meta", payload)
}

func child(id, parent, name string) line {
	return meta(id, designCwd, line{"parent_thread_id": parent, "agent_path": "/root/" + name})
}

func event(sec int, kind string) line {
	return codexLine(sec, "event_msg", line{"type": kind})
}

func turnContext() line {
	return codexLine(0, "turn_context", line{"model": "gpt-6.1-sol"})
}

// tokenCount is the token_count line after the rollout's nth request.
func tokenCount(sec, n int) line {
	return codexLine(sec, "event_msg", line{"type": "token_count", "info": line{
		"total_token_usage": line{
			"input_tokens": 1000 * n, "cached_input_tokens": 200 * n, "output_tokens": 100 * n, "total_tokens": 1100 * n,
		},
	}})
}

func command(started, ended int, script string) line {
	at, err := time.Parse(time.RFC3339Nano, stamp(started))
	if err != nil {
		panic(err)
	}
	return codexLine(ended, "event_msg", line{
		"type": "item_completed", "started_at_ms": at.UnixMilli(),
		"item": line{"type": "CommandExecution", "command": []string{"/bin/zsh", "-lc", script}, "exit_code": 0},
	})
}

// writeRollout writes the rollout of thread id under dir, compressed when dir
// is archived_sessions.
func writeRollout(t *testing.T, home, dir, id string, lines ...line) {
	t.Helper()
	var b strings.Builder
	for _, l := range lines {
		b.Write(marshal(t, l))
		b.WriteByte('\n')
	}
	path := filepath.Join(home, dir, "2026", "12", "01", "rollout-2026-12-01T10-00-00-"+id+".jsonl")
	data := []byte(b.String())
	if dir == "archived_sessions" {
		enc, err := zstd.NewWriter(nil)
		if err != nil {
			t.Fatal(err)
		}
		path, data = path+".zst", enc.EncodeAll(data, nil)
	}
	writeFile(t, path, data)
}

func newCodexHomes(t *testing.T) designstats.Homes {
	t.Helper()
	homes := newHomes(t)
	homes.Codex = t.TempDir()
	return homes
}

func assertCodexStep(t *testing.T, name string, got *schema.DesignStepStat, seconds, requests int) {
	t.Helper()
	if got == nil || got.Seconds == nil {
		t.Errorf("%s = %+v, want measured seconds", name, got)
		return
	}
	if *got.Seconds != seconds {
		t.Errorf("%s seconds = %d, want %d", name, *got.Seconds, seconds)
	}
	if want := float64(requests) * codexCost; math.Abs(got.Cost-want) > 1e-9 {
		t.Errorf("%s cost = %v, want %v", name, got.Cost, want)
	}
	if want := requests * codexTokens; got.Tokens != want {
		t.Errorf("%s tokens = %d, want %d", name, got.Tokens, want)
	}
}

func TestMeasure_CodexDesignCountsItsSubagents(t *testing.T) {
	t.Parallel()
	homes := newCodexHomes(t)
	if err := conversations.Save(homes.Conversations, conversations.Record{ID: "main-thread", Harness: "codex", Ticket: "demo:shiny"}); err != nil {
		t.Fatal(err)
	}
	writeRollout(t, homes.Codex, "sessions", "main-thread",
		meta("main-thread", otherCwd, nil),
		event(0, "task_started"),
		turnContext(),
		command(10, 12, "gx agent step spec"),
		tokenCount(20, 1),
		tokenCount(100, 2),
		codexLine(110, "response_item", line{"type": "function_call", "name": "request_user_input", "call_id": "q1"}),
		codexLine(900, "response_item", line{"type": "function_call_output", "call_id": "q1"}),
		event(950, "thread_settings_applied"),
		event(1000, "task_started"),
		codexLine(1005, "event_msg", line{"type": "item_completed", "item": line{"type": "UserMessage"}}),
		tokenCount(1010, 3),
	)
	// A forked child: its rollout starts with a copy of the parent's history.
	forked := []line{
		meta("spec-thread", otherCwd, line{
			"parent_thread_id": "main-thread", "agent_path": "/root/spec_writer", "subagent_history_start_ordinal": 3,
		}),
		meta("main-thread", otherCwd, nil),
		tokenCount(2, 7),
		event(15, "task_started"),
		turnContext(),
		tokenCount(60, 1),
	}
	for i, l := range forked {
		l["ordinal"] = i
	}
	writeRollout(t, homes.Codex, "sessions", "spec-thread", forked...)
	writeRollout(t, homes.Codex, "archived_sessions", "claim-thread",
		meta("claim-thread", otherCwd, line{
			"agent_path": "/root/claim_check_1",
			"source":     line{"subagent": line{"thread_spawn": line{"parent_thread_id": "main-thread"}}},
		}),
		event(40, "task_started"),
		turnContext(),
		tokenCount(70, 1),
	)

	got := measureDesign(t, homes)

	// From the spec agent's start: 15..110 and 1005..1010, less the claim check.
	assertCodexStep(t, "spec", got.Steps.Spec, 70, 4)
	assertCodexStep(t, "claim check", got.Steps.ClaimCheck, 30, 1)
	assertAbsent(t, "review", got.Steps.Review)
	assertAbsent(t, "writing", got.Steps.TicketWriting)

	// The general session total stays the parent's alone.
	tokens, cost, err := metrics.SessionsTotals(metrics.SessionHomes{Codex: homes.Codex},
		[]metrics.SessionRef{{Agent: agent.AgentCodex, Cwd: otherCwd, SessionID: "main-thread"}})
	if err != nil {
		t.Fatal(err)
	}
	if tokens != 3*codexTokens || math.Abs(cost-3*codexCost) > 1e-9 {
		t.Errorf("session totals = %d tokens, $%v, want the parent's 3 requests", tokens, cost)
	}
}

func TestMeasure_CodexStepsByCommandAndAgentName(t *testing.T) {
	t.Parallel()
	homes := newCodexHomes(t)
	writeRollout(t, homes.Codex, "sessions", "main-thread",
		meta("main-thread", "/code/elsewhere", nil),
		turnContext(),
		event(10, "task_started"),
		command(10, 11, "gx tickets set demo:shiny --design-step spec && gx agent step spec"),
		tokenCount(400, 1),
	)
	// The same thread, left behind compressed: the plain file wins.
	writeRollout(t, homes.Codex, "archived_sessions", "main-thread",
		meta("main-thread", designCwd, nil),
		turnContext(),
		command(10, 11, "gx agent step spec"),
		tokenCount(400, 5),
	)
	for name, at := range map[string]int{"review_spec": 100, "re_review": 150, "writer_1_2": 200} {
		writeRollout(t, homes.Codex, "sessions", name,
			child(name, "main-thread", name), turnContext(), event(at, "task_started"), tokenCount(at+10, 1))
	}
	// A grandchild belongs to the Design too.
	writeRollout(t, homes.Codex, "sessions", "grandchild",
		child("grandchild", "writer_1_2", "explore"), turnContext(), event(220, "task_started"), tokenCount(230, 1))
	// Under /tmp, so not a main, and neither is its child taken.
	writeRollout(t, homes.Codex, "sessions", "tmp-thread",
		meta("tmp-thread", "/tmp/demo/shiny-design", nil), turnContext(), command(10, 11, "gx agent step spec"), tokenCount(20, 1))
	writeRollout(t, homes.Codex, "sessions", "tmp-child",
		child("tmp-child", "tmp-thread", "writer_2"), turnContext(), tokenCount(300, 1))

	got := measureDesign(t, homes)

	assertCodexStep(t, "spec", got.Steps.Spec, 90, 0)
	assertCodexStep(t, "review", got.Steps.Review, 100, 2)
	assertCodexStep(t, "writing", got.Steps.TicketWriting, 200, 3)
}
