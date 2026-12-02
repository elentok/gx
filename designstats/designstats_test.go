package designstats_test

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/designstats"
)

// Each seeded response has the same usage, so a step's cost and tokens are a
// count of its responses times these.
const (
	responseTokens = 1000 + 100 + 200 + 300
	responseCost   = (1000*2 + 100*10 + 200*0.20 + 300*2.50) / 1_000_000.0
)

type line map[string]any

func stamp(sec int) string {
	return time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Add(time.Duration(sec) * time.Second).Format(time.RFC3339Nano)
}

func prompt(sec int) line {
	return line{"type": "user", "timestamp": stamp(sec), "message": line{"content": "go on"}}
}

func result(sec int, callID string) line {
	return resultWith(sec, callID, false)
}

func resultWith(sec int, callID string, failed bool) line {
	return line{"type": "user", "timestamp": stamp(sec), "message": line{"content": []line{
		{"type": "tool_result", "tool_use_id": callID, "is_error": failed, "content": "ok"},
	}}}
}

func response(sec int, id string, calls ...line) line {
	return line{"type": "assistant", "timestamp": stamp(sec), "message": line{
		"id":      id,
		"model":   "claude-sonnet-5",
		"content": calls,
		"usage": line{
			"input_tokens": 1000, "output_tokens": 100,
			"cache_read_input_tokens": 200, "cache_creation_input_tokens": 300,
		},
	}}
}

func call(id, name string, input line) line {
	return line{"type": "tool_use", "id": id, "name": name, "input": input}
}

func bash(id, command string) line {
	return call(id, "Bash", line{"command": command})
}

func writeTranscript(t *testing.T, path string, lines ...line) string {
	t.Helper()
	var b strings.Builder
	for _, l := range lines {
		b.Write(marshal(t, l))
		b.WriteByte('\n')
	}
	writeFile(t, path, []byte(b.String()))
	return path
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func writeFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSubagent(t *testing.T, main, name, description string, lines ...line) {
	t.Helper()
	base := filepath.Join(strings.TrimSuffix(main, ".jsonl"), "subagents", name)
	writeTranscript(t, base+".jsonl", lines...)
	writeFile(t, base+".meta.json", marshal(t, line{"description": description}))
}

func measure(t *testing.T, mains ...string) designstats.Stats {
	t.Helper()
	got, err := designstats.MeasureClaude(mains, "demo", "shiny")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func assertStep(t *testing.T, name string, got *designstats.Step, seconds, responses int) {
	t.Helper()
	if got == nil || got.Seconds == nil {
		t.Errorf("%s = %+v, want measured seconds", name, got)
		return
	}
	if *got.Seconds != seconds {
		t.Errorf("%s seconds = %d, want %d", name, *got.Seconds, seconds)
	}
	if want := float64(responses) * responseCost; math.Abs(got.Cost-want) > 1e-9 {
		t.Errorf("%s cost = %v, want %v", name, got.Cost, want)
	}
	if want := responses * responseTokens; got.Tokens != want {
		t.Errorf("%s tokens = %d, want %d", name, got.Tokens, want)
	}
}

func assertAbsent(t *testing.T, name string, got *designstats.Step) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %+v, want absent", name, *got)
	}
}

func TestMeasureClaude_StepsOfADesign(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	stepSpec := response(10, "m1", bash("c1", "gx agent step spec"))
	claim := response(100, "m2", call("c2", "Agent", line{"description": "claim check pass 1"}))
	main := writeTranscript(t, filepath.Join(dir, "a.jsonl"),
		prompt(0),
		stepSpec,
		result(12, "c1"),
		claim, claim, // one response in two lines
		result(160, "c2"),
		response(170, "m3", call("c3", "AskUserQuestion", line{})),
		result(1170, "c3"), // the person's answer
		response(1180, "m4", bash("c4", "make")),
		result(1480, "c4"), // a permission prompt, then the run
		response(1490, "m5", bash("c5", `gx tickets set demo:shiny --design-step review`)),
		result(1491, "c5"),
		response(1590, "m6"),
		prompt(2590),
		response(2600, "m7", bash("c7", "cd /tmp && gx tickets draft shiny-impl <<'EOF'\ngx agent step spec\nEOF")),
		result(2601, "c7"),
		response(2700, "m8", bash("c8", "gx tickets publish demo:shiny-impl")),
		result(2705, "c8"),
		response(2800, "m9"),
	)
	resumed := writeTranscript(t, filepath.Join(dir, "b.jsonl"), stepSpec)
	writeSubagent(t, main, "agent-claim", "claim check pass 1",
		prompt(100), response(160, "cc1"))

	got := measure(t, main, resumed)

	// The claim check's time is inside the spec window and taken out of it.
	assertStep(t, "spec", got.Spec, 420, 4)
	assertStep(t, "claim check", got.ClaimCheck, 60, 1)
	assertStep(t, "review", got.Review, 110, 2)
	assertStep(t, "writing", got.Writing, 105, 2)
}

func TestMeasureClaude_MissingStepsAreAbsent(t *testing.T) {
	t.Parallel()
	main := writeTranscript(t, filepath.Join(t.TempDir(), "a.jsonl"),
		prompt(0),
		response(10, "m1", bash("c1", "gx agent step spec")),
		result(40, "c1"),
	)

	got := measure(t, main)

	assertStep(t, "spec", got.Spec, 30, 1)
	assertAbsent(t, "claim check", got.ClaimCheck)
	assertAbsent(t, "review", got.Review)
	assertAbsent(t, "writing", got.Writing)
}

func TestMeasureClaude_SubagentsAndMarks(t *testing.T) {
	t.Parallel()
	main := writeTranscript(t, filepath.Join(t.TempDir(), "a.jsonl"),
		prompt(0),
		response(10, "m1"), // before the spec starts
		prompt(400),
		response(400, "m2", call("c2", "Skill", line{"skill": "gx-to-tickets"})),
		result(401, "c2"),
		response(500, "m3", bash("c3", "gx tickets publish shiny-impl --dry-run")),
		result(501, "c3"),
		response(600, "m4", bash("c4", "gx tickets publish shiny-impl")),
		resultWith(601, "c4", true),
		response(700, "m5", bash("c5", `gx tickets publish "demo:shiny-impl"`)),
		result(702, "c5"),
		response(800, "m6"),
	)
	// The spec agent is continued after the review starts.
	writeSubagent(t, main, "agent-spec", "Write the spec",
		prompt(20), response(50, "s1"), prompt(300), response(320, "s2"))
	writeSubagent(t, main, "agent-review", "Review the spec",
		prompt(200), response(230, "r1"))
	writeSubagent(t, main, "agent-early", "Look around",
		prompt(5), response(15, "e1"))
	writeSubagent(t, main, "agent-writer", "writer 1",
		prompt(450), response(460, "w1"))

	got := measure(t, main)

	assertStep(t, "spec", got.Spec, 30, 1)
	assertStep(t, "review", got.Review, 50, 2)
	// 400..401 and the main gaps after it, to the publish that succeeded.
	assertStep(t, "writing", got.Writing, 302, 5)
	assertAbsent(t, "claim check", got.ClaimCheck)
}
