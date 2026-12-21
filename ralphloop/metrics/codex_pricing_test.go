package metrics

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/costfigures"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/internal/fixture"
)

// writeCodexRollout writes a rollout of count equal requests, each with the
// given input and output tokens and none cached.
func writeCodexRollout(t *testing.T, codexHome, cwd, id, model string, count, input, output int) {
	t.Helper()
	lines := []string{
		fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:00Z","type":"session_meta","payload":{"id":%q,"cwd":%q}}`, id, cwd),
		fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:00Z","type":"turn_context","payload":{"model":%q}}`, model),
	}
	for i := 1; i <= count; i++ {
		lines = append(lines, fmt.Sprintf(`{"timestamp":"2026-01-01T00:00:01Z","type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":%d},"total_token_usage":{"input_tokens":%d,"cached_input_tokens":0,"output_tokens":%d,"total_tokens":%d}}}}`,
			input, i*input, i*output, i*(input+output)))
	}
	path := filepath.Join(codexHome, "sessions", "rollout-"+id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCodexCost_EveryRowInBothColumns(t *testing.T) {
	// Each cell is input / cached input / output, USD per million tokens.
	rows := []struct {
		model        string
		normal, long [3]float64
	}{
		{"gpt-6.2-astra", [3]float64{8, 0.40, 40}, [3]float64{16, 0.80, 60}},
		{"gpt-6.2-sol", [3]float64{2, 0.10, 10}, [3]float64{4, 0.20, 15}},
		{"gpt-6.1-sol", [3]float64{2, 0.10, 10}, [3]float64{4, 0.20, 15}},
		{"gpt-6.1-terra", [3]float64{1, 0.05, 5}, [3]float64{2, 0.10, 7.50}},
		{"gpt-6-astra", [3]float64{10, 1, 50}, [3]float64{20, 2, 75}},
		{"gpt-6-sol", [3]float64{2, 0.20, 10}, [3]float64{4, 0.40, 15}},
		{"gpt-6-luna", [3]float64{0.10, 0.01, 0.50}, [3]float64{0.20, 0.02, 0.75}},
		{"gpt-5.6-sol", [3]float64{5, 0.50, 30}, [3]float64{10, 1, 45}},
		{"gpt-5.6-terra", [3]float64{2, 0.20, 12}, [3]float64{4, 0.40, 18}},
		{"gpt-5.6-luna", [3]float64{0.20, 0.02, 1.20}, [3]float64{0.40, 0.04, 1.80}},
		{"gpt-5.5", [3]float64{5, 0.50, 30}, [3]float64{10, 1, 45}},
		{"gpt-5.4", [3]float64{2.50, 0.25, 15}, [3]float64{5, 0.50, 22.50}},
		{"gpt-5.4-mini", [3]float64{0.75, 0.075, 4.50}, [3]float64{0.75, 0.075, 4.50}},
		{"gpt-5.3-codex", [3]float64{1.75, 0.175, 14}, [3]float64{1.75, 0.175, 14}},
	}
	for _, row := range rows {
		for _, column := range []struct {
			name   string
			prompt int
			rate   [3]float64
		}{
			{"normal", 272_000, row.normal},
			{"long", 272_001, row.long},
		} {
			// 1M input of which 200K cached, and 100K output.
			got := CodexCost([]codexsession.Request{{Model: row.model, Prompt: column.prompt, Input: 1_000_000, Cached: 200_000, Output: 100_000}})
			want := 0.8*column.rate[0] + 0.2*column.rate[1] + 0.1*column.rate[2]
			if math.Abs(got-want) > 1e-9 {
				t.Errorf("%s %s = %v, want %v", row.model, column.name, got, want)
			}
		}
	}
}

func TestCodexCost_CacheWriteAndFallbacks(t *testing.T) {
	tests := []struct {
		name    string
		request codexsession.Request
		want    float64
	}{
		// 600K uncached at 2, 100K cached at 0.10, 300K written at 2.50.
		{"cache write", codexsession.Request{Model: "gpt-6.1-sol", Input: 1_000_000, Cached: 100_000, Written: 300_000}, 1.96},
		{"long cache write", codexsession.Request{Model: "gpt-6.1-sol", Prompt: 300_000, Input: 1_000_000, Written: 1_000_000}, 5},
		{"cached and written above input", codexsession.Request{Model: "gpt-6.1-sol", Input: 100_000, Cached: 1_000_000}, 0.10},
		{"unknown version takes the family's newest", codexsession.Request{Model: "gpt-7-astra", Input: 1_000_000}, 8},
		{"unknown terra", codexsession.Request{Model: "gpt-5.5-terra", Input: 1_000_000}, 1},
		{"unknown luna", codexsession.Request{Model: "gpt-7-luna", Input: 1_000_000}, 0.10},
		{"unknown family takes the newest sol", codexsession.Request{Model: "gpt-5.5-codex", Input: 1_000_000}, 2},
		{"no model takes the newest sol", codexsession.Request{Input: 1_000_000}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CodexCost([]codexsession.Request{tt.request}); math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("cost = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCodexRequestCostKinds_AddUpAndExposeTheFacts(t *testing.T) {
	tests := []struct {
		name     string
		request  codexsession.Request
		costs    costfigures.KindCosts
		rates    costfigures.KindRates
		long     bool
		fallback bool
		row      string
	}{
		{"normal", codexsession.Request{Model: "gpt-6.1-sol", Input: 1_000_000, Output: 100_000},
			costfigures.KindCosts{Input: 2, Output: 1}, costfigures.KindRates{Input: 2, CacheRead: 0.10, CacheWrite5m: 2.50, Output: 10}, false, false, "gpt-6.1-sol"},
		{"cached and written", codexsession.Request{Model: "gpt-6.1-sol", Input: 1_000_000, Cached: 100_000, Written: 300_000},
			costfigures.KindCosts{Input: 1.2, CacheRead: 0.01, CacheWrite: 0.75}, costfigures.KindRates{Input: 2, CacheRead: 0.10, CacheWrite5m: 2.50, Output: 10}, false, false, "gpt-6.1-sol"},
		{"long prompt", codexsession.Request{Model: "gpt-6.1-sol", Prompt: 300_000, Input: 1_000_000, Written: 1_000_000},
			costfigures.KindCosts{CacheWrite: 5}, costfigures.KindRates{Input: 4, CacheRead: 0.20, CacheWrite5m: 5, Output: 15}, true, false, "gpt-6.1-sol"},
		{"cached and written above input", codexsession.Request{Model: "gpt-6.1-sol", Input: 100_000, Cached: 1_000_000},
			costfigures.KindCosts{CacheRead: 0.10}, costfigures.KindRates{Input: 2, CacheRead: 0.10, CacheWrite5m: 2.50, Output: 10}, false, false, "gpt-6.1-sol"},
		{"unknown version", codexsession.Request{Model: "gpt-7-astra", Input: 1_000_000},
			costfigures.KindCosts{Input: 8}, costfigures.KindRates{Input: 8, CacheRead: 0.40, CacheWrite5m: 10, Output: 40}, false, true, "gpt-6.2-astra"},
		{"no model", codexsession.Request{Input: 1_000_000},
			costfigures.KindCosts{Input: 2}, costfigures.KindRates{Input: 2, CacheRead: 0.10, CacheWrite5m: 2.50, Output: 10}, false, true, "gpt-6.2-sol"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CodexRequestCostKinds(tt.request)
			for name, pair := range map[string][2]float64{"input": {got.Costs.Input, tt.costs.Input},
				"read": {got.Costs.CacheRead, tt.costs.CacheRead}, "write": {got.Costs.CacheWrite, tt.costs.CacheWrite},
				"output": {got.Costs.Output, tt.costs.Output}} {
				if math.Abs(pair[0]-pair[1]) > 1e-9 {
					t.Errorf("%s = %v, want %v", name, pair[0], pair[1])
				}
			}
			if got.Costs.Total() != CodexRequestCost(tt.request) {
				t.Errorf("kinds total %v != CodexRequestCost %v", got.Costs.Total(), CodexRequestCost(tt.request))
			}
			if got.Rates != tt.rates || got.LongPrompt != tt.long || got.Fallback != tt.fallback || got.Row != tt.row || got.Write1hTokens != 0 {
				t.Errorf("rates=%+v long=%v fallback=%v row=%q, want %+v %v %v %q", got.Rates, got.LongPrompt, got.Fallback, got.Row, tt.rates, tt.long, tt.fallback, tt.row)
			}
		})
	}
}

// The costs here are worked out by hand from the two price tables.
func TestSessionsTotals_SeededSessionsMatchThePriceTables(t *testing.T) {
	const cwd = "/work/tree"
	home := t.TempDir()
	homes := SessionHomes{Claude: home, Codex: filepath.Join(home, ".codex")}
	// 1M input in four requests under 272K, and 100K output.
	writeCodexRollout(t, homes.Codex, cwd, "codex-sol", "gpt-6.1-sol", 4, 250_000, 25_000)
	writeCodexRollout(t, homes.Codex, cwd, "codex-long", "gpt-6.1-sol", 1, 1_000_000, 100_000)
	fixture.WriteFakeTranscript(t, home, cwd, "opus", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), [3]any{"claude-opus-5-5", 1_000_000, 0})

	for _, tt := range []struct {
		ref  SessionRef
		want float64
	}{
		{SessionRef{Agent: agent.AgentCodex, Cwd: cwd, SessionID: "codex-sol"}, 3.00},
		{SessionRef{Agent: agent.AgentCodex, Cwd: cwd, SessionID: "codex-long"}, 5.50},
		// 1M input at 4 and 10 output at 20.
		{SessionRef{Agent: agent.AgentClaude, Cwd: cwd, SessionID: "opus"}, 4.0002},
	} {
		_, cost, err := SessionsTotals(homes, []SessionRef{tt.ref})
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(cost-tt.want) > 1e-9 {
			t.Errorf("%s cost = %v, want %v", tt.ref.SessionID, cost, tt.want)
		}
	}
}
