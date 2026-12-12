package metrics

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/elentok/gx/transcript"
)

func assistantLine(ts string, in, out int) string {
	id := fmt.Sprintf("%s_%d", ts, in)
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_%s","message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":%d}}}`+"\n", ts, id, id, in, out)
}

// A response's lines share a request and message id. It counts once across all
// files, on the day of its earliest line.
func TestRepeatedMessageLinesCountOnce(t *testing.T) {
	const cwd, session = "/work/tree", "sess-1"
	home := t.TempDir()
	path := transcript.PathIn(home, cwd, session)
	subDir := filepath.Join(filepath.Dir(path), session, "subagents")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	line := func(ts string) string {
		return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":"req_a","message":{"id":"msg_a","model":"claude-sonnet-4-5","usage":{"input_tokens":1000,"output_tokens":10}}}`+"\n", ts)
	}
	main := line("2026-01-01T23:59:00Z") + line("2026-01-02T00:01:00Z")
	if err := os.WriteFile(path, []byte(main), 0644); err != nil {
		t.Fatal(err)
	}
	sub := line("2026-01-02T00:02:00Z") + line("2026-01-02T00:03:00Z")
	if err := os.WriteFile(filepath.Join(subDir, "agent-a.jsonl"), []byte(sub), 0644); err != nil {
		t.Fatal(err)
	}

	total, ok, err := ReadTranscriptUsage(path)
	if err != nil || !ok {
		t.Fatalf("ReadTranscriptUsage() ok = %v, err = %v", ok, err)
	}
	wantCost := 2 * TurnCost(transcript.Usage{Model: "claude-sonnet-4-5", InputTokens: 1000, OutputTokens: 10})
	if total.TotalTokens != 2020 || math.Abs(total.Cost-wantCost) > 1e-9 {
		t.Errorf("total = %d / %v, want 2020 / %v", total.TotalTokens, total.Cost, wantCost)
	}

	days, err := ClaudeSessionDays(home, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 || days[0].Day != "2026-01-01" || days[0].Tokens != 1010 {
		t.Errorf("days = %+v, want only Jan 1 with 1010 tokens", days)
	}
}

func TestSessionDaysClaude(t *testing.T) {
	const cwd, session = "/work/tree", "sess-1"
	loc := time.FixedZone("plus2", 2*60*60)
	home := t.TempDir()

	path := transcript.PathIn(home, cwd, session)
	subDir := filepath.Join(filepath.Dir(path), session, "subagents")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}
	// 21:30Z is 23:30 local on Jan 1; 22:30Z is 00:30 local on Jan 2.
	main := assistantLine("2026-01-01T21:30:00Z", 1000, 10) +
		assistantLine("2026-01-01T22:30:00Z", 2000, 20) +
		`{"type":"assistant","timestamp":"2026-01-01T22:`
	if err := os.WriteFile(path, []byte(main), 0644); err != nil {
		t.Fatal(err)
	}
	sub := assistantLine("2026-01-01T22:40:00Z", 500, 5)
	if err := os.WriteFile(filepath.Join(subDir, "agent-a.jsonl"), []byte(sub), 0644); err != nil {
		t.Fatal(err)
	}

	days, err := ClaudeSessionDays(home, loc)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 2 || days[0].Day != "2026-01-01" || days[1].Day != "2026-01-02" {
		t.Fatalf("days = %+v, want Jan 1 and Jan 2", days)
	}
	if days[0].SessionID != session {
		t.Errorf("SessionID = %q, want %q", days[0].SessionID, session)
	}
	if days[0].Tokens != 1010 || days[1].Tokens != 2020+505 {
		t.Errorf("tokens = %d, %d; want 1010 and 2525", days[0].Tokens, days[1].Tokens)
	}

	total, err := readTranscriptStats(path)
	if err != nil {
		t.Fatal(err)
	}
	var tokens int
	var cost float64
	for _, d := range days {
		tokens += d.Tokens
		cost += d.Cost
	}
	if tokens != total.totalTokens || math.Abs(cost-total.cost) > 1e-9 {
		t.Errorf("day sums = %d / %v, want totals %d / %v", tokens, cost, total.totalTokens, total.cost)
	}
}

func responseLine(ts, req, msg, model string, in, w5, w1, read, out int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":%q,"message":{"id":%q,"model":%q,"usage":{"input_tokens":%d,"cache_creation_input_tokens":%d,"cache_creation":{"ephemeral_5m_input_tokens":%d,"ephemeral_1h_input_tokens":%d},"cache_read_input_tokens":%d,"output_tokens":%d}}}`+"\n",
		ts, req, msg, model, in, w5+w1, w5, w1, read, out)
}

func observeFiles(t *testing.T, files map[string]string) []ClaudeObservation {
	t.Helper()
	dir := t.TempDir()
	var names []string
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	var obs []ClaudeObservation
	for _, name := range names {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(files[name]), 0644); err != nil {
			t.Fatal(err)
		}
		got, _, err := transcript.ReadClaudeResponseObservations(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range got {
			obs = append(obs, ClaudeObservation{Source: name, Observation: o})
		}
	}
	return obs
}

func TestReconcileClaudeResponses(t *testing.T) {
	loc := time.FixedZone("plus2", 2*60*60)
	files := map[string]string{
		"main.jsonl": responseLine("2026-01-01T21:59:00Z", "req_1", "msg_1", "claude-sonnet-4-5", 1, 1, 1, 1, 3) +
			responseLine("2026-01-01T22:01:00Z", "req_1", "msg_1", "claude-opus-5-5", 2, 3, 5, 7, 11) +
			// Shares only the message ID, and only the request ID.
			responseLine("2026-01-01T22:02:00Z", "req_2", "msg_1", "claude-opus-5-5", 1, 0, 0, 0, 1) +
			responseLine("2026-01-01T22:03:00Z", "req_1", "msg_2", "claude-opus-5-5", 1, 0, 0, 0, 1) +
			// Equal output, different payloads: the larger key wins in any order.
			responseLine("2026-01-01T22:04:00Z", "req_3", "msg_3", "claude-opus-5-5", 5, 0, 0, 0, 4) +
			responseLine("2026-01-01T22:05:00Z", "req_3", "msg_3", "claude-opus-5-5", 9, 0, 0, 0, 4) +
			// Missing a component, on Jan 2 local.
			responseLine("2026-01-01T22:06:00Z", "", "msg_4", "claude-opus-5-5", 1, 0, 0, 0, 1) +
			responseLine("2026-01-01T22:07:00Z", "req_5", "", "claude-opus-5-5", 1, 0, 0, 0, 1),
		"child.jsonl": responseLine("2026-01-01T22:30:00Z", "req_1", "msg_1", "claude-opus-5-5", 2, 3, 5, 7, 11),
	}
	obs := observeFiles(t, files)
	got := ReconcileClaudeResponses(obs, loc)

	if len(got.Responses) != 4 {
		t.Fatalf("responses = %+v, want 4 distinct pairs", got.Responses)
	}
	var r1 ClaudeResponse
	for _, r := range got.Responses {
		if r.RequestID == "req_1" && r.MessageID == "msg_1" {
			r1 = r
		}
	}
	wantUsage := transcript.Usage{Model: "claude-opus-5-5", At: time.Date(2026, 1, 1, 21, 59, 0, 0, time.UTC),
		InputTokens: 2, OutputTokens: 11, CacheReadInputTokens: 7, CacheCreationInputTokens: 8,
		CacheCreation5mInputTokens: 3, CacheCreation1hInputTokens: 5}
	if r1.Usage != wantUsage || r1.Day != "2026-01-01" || math.Abs(r1.CostUSD-0.0002844) > 1e-12 {
		t.Errorf("req_1/msg_1 = %+v, want usage %+v day 2026-01-01 cost 0.0002844", r1, wantUsage)
	}
	if want := []string{"child.jsonl", "main.jsonl"}; fmt.Sprint(r1.Sources) != fmt.Sprint(want) {
		t.Errorf("sources = %v, want %v", r1.Sources, want)
	}
	if fmt.Sprint(got.Coverage.IncompleteDays) != "[2026-01-02]" || got.Coverage.UnknownDay {
		t.Errorf("coverage = %+v, want Jan 2 incomplete", got.Coverage)
	}

	for i := range obs {
		rotated := append(append([]ClaudeObservation{}, obs[i:]...), obs[:i]...)
		reversed := make([]ClaudeObservation, len(rotated))
		for j, o := range rotated {
			reversed[len(rotated)-1-j] = o
		}
		for _, in := range [][]ClaudeObservation{rotated, reversed} {
			if again := ReconcileClaudeResponses(in, loc); !reflect.DeepEqual(again, got) {
				t.Fatalf("order changed the result:\n%+v\nvs\n%+v", again, got)
			}
		}
	}
	for _, r := range got.Responses {
		if r.RequestID == "req_3" && r.Usage.InputTokens != 9 {
			t.Errorf("tie-break picked input %d, want 9", r.Usage.InputTokens)
		}
	}
}
