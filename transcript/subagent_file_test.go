package transcript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadSubagentFile_DedupesTokensAndFindsTheOpenCall(t *testing.T) {
	t.Parallel()
	lines := []string{
		// Two lines of one API message: same id, same usage.
		`{"isSidechain":true,"type":"assistant","message":{"id":"m1","model":"claude-a","usage":{"input_tokens":100,"output_tokens":50,"cache_read_input_tokens":9999},"content":[{"type":"thinking","thinking":"x"}]}}`,
		`{"isSidechain":true,"type":"assistant","message":{"id":"m1","model":"claude-a","usage":{"input_tokens":100,"output_tokens":50},"content":[{"type":"tool_use","id":"t1","name":"Read","input":{"file_path":"/a"}}]}}`,
		`{"isSidechain":true,"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"x"}]}}`,
		`{"isSidechain":true,"type":"assistant","timestamp":"2026-01-02T03:04:05.5Z","message":{"id":"m2","model":"claude-b","usage":{"input_tokens":120,"output_tokens":28},"content":[{"type":"tool_use","id":"t2","name":"Bash","input":{"command":"ls /private/tmp"}}]}}`,
		// A later line with no tool call does not move LastCallAt.
		`{"isSidechain":true,"type":"assistant","timestamp":"2026-01-02T03:09:00Z","message":{"id":"m2","content":[{"type":"text","text":"x"}]}}`,
	}
	p := filepath.Join(t.TempDir(), "agent-x.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSubagentFile(p)
	want := SubagentDetails{Model: "claude-b", Tokens: 298, ToolCalls: 2, CurrentCall: InFlightTool{Kind: InFlightShell, Label: "ls /private/tmp"},
		LastCallAt: time.Date(2026, 1, 2, 3, 4, 5, 500_000_000, time.UTC)}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestReadSubagentFile_EndedAtIsTheFinalEndTurnMessage(t *testing.T) {
	t.Parallel()
	endTurn := `{"isSidechain":true,"type":"assistant","timestamp":"2026-01-02T03:09:00Z","message":{"id":"m3","stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}`
	resumed := `{"isSidechain":true,"type":"user","timestamp":"2026-01-02T03:10:00Z","message":{"content":"more"}}`
	for name, tc := range map[string]struct {
		lines []string
		want  time.Time
	}{
		"ended":                {[]string{endTurn}, time.Date(2026, 1, 2, 3, 9, 0, 0, time.UTC)},
		"a later message ends": {[]string{endTurn, resumed}, time.Time{}},
		"still working":        {[]string{`{"isSidechain":true,"type":"assistant","message":{"id":"m4","stop_reason":"tool_use","content":[]}}`}, time.Time{}},
	} {
		p := filepath.Join(t.TempDir(), "agent-x.jsonl")
		if err := os.WriteFile(p, []byte(strings.Join(tc.lines, "\n")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := ReadSubagentFile(p)
		if err != nil || !got.EndedAt.Equal(tc.want) {
			t.Errorf("%s: EndedAt = %v, %v; want %v", name, got.EndedAt, err, tc.want)
		}
	}
}
