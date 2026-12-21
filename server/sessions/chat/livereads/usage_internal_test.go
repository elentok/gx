package livereads

import (
	"fmt"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/costwire"
	"github.com/elentok/gx/transcript"
)

const (
	testCwd  = "/work/proj"
	testConv = "019f7c18-ff7f-7382-a353-e80c020defdb"
)

// fakeSource answers only what these reads call; any other Source method panics
// on the nil embed.
type fakeSource struct {
	chat.Source
	codexHome string
}

func (f fakeSource) CodexHome(string) (string, error) { return f.codexHome, nil }

func newReads(src chat.Source, cfg chat.Config) *Reads {
	c := chat.New(chat.Deps{Config: cfg, Source: src, Log: slog.New(slog.DiscardHandler)})
	return New(Deps{Config: cfg, Source: src, Chat: c})
}

func writeLines(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestConversationUsageCodexCategories(t *testing.T) {
	src := fakeSource{codexHome: t.TempDir()}
	path := filepath.Join(src.codexHome, "sessions", "rollout-"+testConv+".jsonl")
	model := `{"type":"turn_context","payload":{"model":"gpt-6.2-sol"}}`
	data := `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"cache_write_input_tokens":10},"total_token_usage":{"input_tokens":300,"cached_input_tokens":200,"cache_write_input_tokens":20,"output_tokens":50,"reasoning_output_tokens":30,"total_tokens":350},"model_context_window":475000}}}`
	writeLines(t, path, model, data)
	r := newReads(src, chat.Config{})
	m := chat.Meta{ID: "s1", Harness: "codex", ConversationID: testConv}
	got := r.ConversationUsage(m)
	if got == nil {
		t.Fatal("no usage")
	}
	if got.Scope != "thread" || got.InputTokens != 30 || got.CacheReadTokens != 60 || got.CacheCreationTokens != 10 || got.FirstContext != 100 || got.ModelContextWindow != 475000 {
		t.Fatalf("usage = %+v", got)
	}
	assertEstimatedCost(t, got, 0.00073)

	// Repeated counts add nothing. The next increment uses the new model's rate.
	switched := `{"type":"turn_context","payload":{"model":"gpt-6.1-terra"}}`
	next := `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100},"total_token_usage":{"input_tokens":400,"cached_input_tokens":200,"cache_write_input_tokens":20,"output_tokens":50,"total_tokens":450}}}}`
	writeLines(t, path, model, data, data, switched, next)
	assertEstimatedCost(t, r.ConversationUsage(m), 0.00083)

	m.ConversationID = "019f7c18-0000-7382-a353-e80c020defdb"
	if got := r.ConversationUsage(m); got != nil {
		t.Fatalf("usage after /clear = %+v, want none", got)
	}
	writeLines(t, filepath.Join(filepath.Dir(path), "rollout-"+m.ConversationID+".jsonl"), switched, data)
	assertEstimatedCost(t, r.ConversationUsage(m), 0.000365)
}

func assertEstimatedCost(t *testing.T, usage *wire.SessionUsage, want float64) {
	t.Helper()
	if usage == nil || usage.EstimatedCost == nil {
		t.Fatalf("no estimated cost in %+v", usage)
	}
	if got := *usage.EstimatedCost; math.Abs(got-want) > 1e-9 {
		t.Fatalf("estimated cost = %f, want %f", got, want)
	}
}

// codexTokenLine is a token_count line with the request's prompt and cumulative totals.
func codexTokenLine(prompt, input, cached, written, output, reasoning int) string {
	return fmt.Sprintf(`{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":%d},"total_token_usage":{"input_tokens":%d,"cached_input_tokens":%d,"cache_write_input_tokens":%d,"output_tokens":%d,"reasoning_output_tokens":%d,"total_tokens":%d}}}}`,
		prompt, input, cached, written, output, reasoning, input+output)
}

func codexTurnContext(model string) string {
	return fmt.Sprintf(`{"type":"turn_context","payload":{"model":%q}}`, model)
}

func codexUsageOf(t *testing.T, lines ...string) *wire.SessionUsage {
	t.Helper()
	src := fakeSource{codexHome: t.TempDir()}
	writeLines(t, filepath.Join(src.codexHome, "sessions", "rollout-"+testConv+".jsonl"), lines...)
	return newReads(src, chat.Config{}).ConversationUsage(chat.Meta{ID: "s1", Harness: "codex", ConversationID: testConv})
}

func assertCostAddsUp(t *testing.T, got *wire.SessionUsage) {
	t.Helper()
	if got == nil || got.Cost == nil || got.EstimatedCost == nil {
		t.Fatalf("no cost breakdown in %+v", got)
	}
	b := got.Cost
	kinds := b.Input.Dollars + b.CacheRead.Dollars + b.CacheWrite.Dollars + b.Output.Dollars
	var models float64
	for _, m := range b.Models {
		models += m.Dollars
	}
	if math.Abs(kinds-*got.EstimatedCost) > 1e-9 || math.Abs(models-*got.EstimatedCost) > 1e-9 {
		t.Fatalf("kinds %f, models %f, total %f", kinds, models, *got.EstimatedCost)
	}
}

func TestConversationUsageCodexCostBreakdownLongPromptAndReasoning(t *testing.T) {
	t.Parallel()
	got := codexUsageOf(t,
		codexTurnContext("gpt-6.2-sol"),
		codexTokenLine(1000, 1000, 400, 100, 50, 20),
		codexTokenLine(300_000, 301_000, 400, 100, 150, 70),
	)
	assertCostAddsUp(t, got)
	b := got.Cost
	if b.LongPromptReplies != 1 || b.PricesRead != metrics.CodexPricesRead() {
		t.Fatalf("breakdown = %+v", b)
	}
	if b.ReasoningTokens == nil || *b.ReasoningTokens != 70 {
		t.Fatalf("reasoning = %v", b.ReasoningTokens)
	}
	if len(b.Models) != 1 || b.Models[0].Role != "" || b.Models[0].FallbackRow != "" || b.Models[0].Name != "gpt-6.2-sol" {
		t.Fatalf("models = %+v", b.Models)
	}
	// The long request has other rates than the first, so no kind has one price.
	if b.Input.PricePerMillion != nil || b.Output.PricePerMillion != nil {
		t.Fatalf("mixed prices carry a price: %+v", b)
	}
}

func TestConversationUsageCodexCostBreakdownOneModelPrices(t *testing.T) {
	t.Parallel()
	got := codexUsageOf(t, codexTurnContext("gpt-6.2-sol"), codexTokenLine(1000, 1000, 400, 100, 50, 0))
	assertCostAddsUp(t, got)
	b := got.Cost
	if b.LongPromptReplies != 0 {
		t.Fatalf("long = %d", b.LongPromptReplies)
	}
	in, w := b.Input.PricePerMillion, b.CacheWrite.PricePerMillion
	if in == nil || w == nil || *w != *in*1.25 || b.CacheRead.PricePerMillion == nil || b.Output.PricePerMillion == nil {
		t.Fatalf("prices = %+v", b)
	}
	if b.Input.Tokens != 500 || b.CacheRead.Tokens != 400 || b.CacheWrite.Tokens != 100 || b.Output.Tokens != 50 {
		t.Fatalf("tokens = %+v", b)
	}
}

func TestConversationUsageCodexCostBreakdownTwoModelsAndFallbacks(t *testing.T) {
	t.Parallel()
	got := codexUsageOf(t,
		codexTurnContext("gpt-6.2-sol"), codexTokenLine(100, 100, 0, 0, 10, 0),
		codexTurnContext("gpt-6.2-astra"), codexTokenLine(200, 300, 0, 0, 20, 0),
		codexTurnContext(""), codexTokenLine(50, 350, 0, 0, 30, 0),
		codexTurnContext("gpt-9-terra"), codexTokenLine(50, 400, 0, 0, 40, 0),
	)
	assertCostAddsUp(t, got)
	b := got.Cost
	if len(b.Models) != 4 || b.Models[0].Name != "gpt-6.2-astra" {
		t.Fatalf("models = %+v", b.Models)
	}
	rows := map[string]string{}
	for _, m := range b.Models {
		if m.Role != "" {
			t.Fatalf("role in %+v", m)
		}
		rows[m.Name] = m.FallbackRow
	}
	if rows["gpt-6.2-astra"] != "" || rows["gpt-6.2-sol"] != "" || rows["gpt-9-terra"] == "" || rows[""] == "" {
		t.Fatalf("fallback rows = %v", rows)
	}
	if b.Input.PricePerMillion != nil || b.Output.PricePerMillion != nil || b.ReasoningTokens == nil || *b.ReasoningTokens != 0 {
		t.Fatalf("breakdown = %+v", b)
	}
}

func TestConversationUsageCodexWithoutPricedRequestHasNoBreakdown(t *testing.T) {
	t.Parallel()
	got := codexUsageOf(t, codexCountLine(100, 150))
	if got == nil || got.EstimatedCost != nil || got.Cost != nil {
		t.Fatalf("usage = %+v", got)
	}
}

func codexCountLine(input, total int) string {
	return fmt.Sprintf(`{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":%d},"total_token_usage":{"total_tokens":%d}}}}`, input, total)
}

func TestConversationUsageCodexParsesOnlyAppendedLines(t *testing.T) {
	t.Parallel()
	src := fakeSource{codexHome: t.TempDir()}
	path := filepath.Join(src.codexHome, "sessions", "rollout-"+testConv+".jsonl")
	writeLines(t, path, codexCountLine(100, 150))
	r := newReads(src, chat.Config{})
	m := chat.Meta{ID: "s1", Harness: "codex", ConversationID: testConv}
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 100 || got.PeakContext != 100 {
		t.Fatalf("usage = %+v", got)
	}

	// The first line keeps its length with another input: a reparse would show it.
	writeLines(t, path, codexCountLine(999, 150), codexCountLine(200, 400))
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 100 || got.PeakContext != 200 {
		t.Fatalf("usage after the append = %+v", got)
	}
}

func claudeUsageFixture(t *testing.T) (config string, m chat.Meta, path, sub string) {
	t.Helper()
	config = t.TempDir()
	m = chat.Meta{ID: "s1", Harness: "claude", Dir: testCwd, ConversationID: testConv}
	path = filepath.Join(config, "projects", transcript.Slugify(testCwd), testConv+".jsonl")
	return config, m, path, filepath.Join(filepath.Dir(path), testConv, "subagents", "agent-a.jsonl")
}

func claudeReads(config string) *Reads {
	return newReads(fakeSource{}, chat.Config{Env: []string{"CLAUDE_CONFIG_DIR=" + config}})
}

func assistantLine(id string, input int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"id":%q,"model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":1}}}`, id, input)
}

// replyLine is an assistant line with every token kind; write1h of the write
// tokens were cached for an hour.
func replyLine(id, model string, input, read, write, write1h, output int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"id":%q,"model":%q,"usage":{"input_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d,"cache_creation":{"ephemeral_1h_input_tokens":%d},"output_tokens":%d}}}`,
		id, model, input, read, write, write1h, output)
}

const (
	sonnet = "claude-sonnet-4-5"
	opus   = "claude-opus-4-5"
)

func costOf(t *testing.T, mainLines, subLines []string) *wire.SessionUsage {
	t.Helper()
	config, m, path, sub := claudeUsageFixture(t)
	writeLines(t, path, mainLines...)
	if subLines != nil {
		writeLines(t, sub, subLines...)
	}
	usage := claudeReads(config).ConversationUsage(m)
	if usage == nil || usage.Cost == nil {
		t.Fatalf("no cost breakdown in %+v", usage)
	}
	return usage
}

func priceOf(k costwire.Kind) float64 {
	if k.PricePerMillion == nil {
		return -1
	}
	return *k.PricePerMillion
}

func TestConversationUsageCostBreakdownPriceRule(t *testing.T) {
	tests := []struct {
		name                       string
		main, sub                  []string
		input, read, write, output float64 // -1 is no price
		write1h                    int64
		models                     int
	}{
		{"one model five-minute writes", []string{replyLine("a", sonnet, 10, 20, 30, 0, 40)}, nil, 3, 0.30, 3.75, 15, 0, 1},
		{"zero-token kind has no price", []string{replyLine("a", sonnet, 10, 0, 30, 0, 40)}, nil, 3, -1, 3.75, 15, 0, 1},
		{"two models", []string{replyLine("a", sonnet, 10, 20, 30, 0, 40)}, []string{replyLine("b", opus, 1, 1, 1, 0, 1)}, -1, -1, -1, -1, 0, 2},
		{"all one-hour writes", []string{replyLine("a", sonnet, 10, 20, 30, 30, 40), replyLine("b", sonnet, 1, 1, 5, 5, 1)}, nil, 3, 0.30, 6, 15, 0, 1},
		{"all one-hour writes across two models", []string{replyLine("a", sonnet, 10, 20, 30, 30, 40)}, []string{replyLine("b", opus, 1, 1, 5, 5, 1)}, -1, -1, -1, -1, 0, 2},
		{"only the subagent writes one-hour", []string{replyLine("a", sonnet, 10, 20, 30, 0, 40)}, []string{replyLine("b", opus, 1, 1, 5, 5, 1)}, -1, -1, -1, -1, 5, 2},
		{"mixed writes", []string{replyLine("a", sonnet, 10, 20, 30, 10, 40)}, nil, 3, 0.30, -1, 15, 10, 1},
		{"synthetic line adds no model", []string{replyLine("a", sonnet, 10, 20, 30, 0, 40), replyLine("b", "<synthetic>", 0, 0, 0, 0, 0)}, nil, 3, 0.30, 3.75, 15, 0, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			usage := costOf(t, tc.main, tc.sub)
			c := usage.Cost
			if priceOf(c.Input) != tc.input || priceOf(c.CacheRead) != tc.read ||
				priceOf(c.CacheWrite) != tc.write || priceOf(c.Output) != tc.output {
				t.Fatalf("prices = %+v, want %v %v %v %v", c, tc.input, tc.read, tc.write, tc.output)
			}
			if c.Write1hTokens != tc.write1h || len(c.Models) != tc.models {
				t.Fatalf("1h tokens %d, models %+v; want %d and %d models", c.Write1hTokens, c.Models, tc.write1h, tc.models)
			}
			kinds := c.Input.Dollars + c.CacheRead.Dollars + c.CacheWrite.Dollars + c.Output.Dollars
			models := 0.0
			for _, m := range c.Models {
				models += m.Dollars
			}
			if math.Abs(kinds-*usage.EstimatedCost) > 1e-9 || math.Abs(models-*usage.EstimatedCost) > 1e-9 {
				t.Fatalf("kinds %f, models %f, total %f", kinds, models, *usage.EstimatedCost)
			}
			if c.PricesRead != metrics.ClaudePricesRead() {
				t.Fatalf("prices read = %q", c.PricesRead)
			}
		})
	}
}

func TestConversationUsageCostBreakdownFallbackRows(t *testing.T) {
	usage := costOf(t, []string{
		replyLine("a", "", 10, 0, 0, 0, 1),
		replyLine("b", "claude-opus-4-3", 10, 0, 0, 0, 1),
		replyLine("c", sonnet, 10, 0, 0, 0, 1),
	}, nil)
	got := map[string]string{}
	for _, m := range usage.Cost.Models {
		got[m.Name] = m.FallbackRow
	}
	want := map[string]string{"": "claude-sonnet-5-5", "claude-opus-4-3": "claude-opus-5-5", sonnet: ""}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("fallback rows = %v, want %v", got, want)
	}
}

func TestConversationUsageCostBreakdownRolesAndOrder(t *testing.T) {
	config, m, path, sub := claudeUsageFixture(t)
	writeLines(t, path, replyLine("a", sonnet, 100, 0, 0, 0, 10), replyLine("b", opus, 1000, 0, 0, 0, 10))
	writeLines(t, sub, replyLine("c", sonnet, 100, 0, 0, 0, 10))
	writeLines(t, filepath.Join(filepath.Dir(sub), "agent-b.jsonl"), replyLine("d", "claude-haiku-4-5", 10, 0, 0, 0, 1))
	r := claudeReads(config)
	usage := r.ConversationUsage(m)
	c := usage.Cost
	var roles []string
	for _, model := range c.Models {
		roles = append(roles, model.Name+":"+model.Role)
	}
	want := []string{opus + ":main", sonnet + ":both", "claude-haiku-4-5:subagent"}
	if !reflect.DeepEqual(roles, want) {
		t.Fatalf("models = %v, want %v", roles, want)
	}
	if c.SubagentDollars <= 0 || math.Abs(c.MainDollars+c.SubagentDollars-*usage.EstimatedCost) > 1e-9 {
		t.Fatalf("main %f + sub %f != %f", c.MainDollars, c.SubagentDollars, *usage.EstimatedCost)
	}

	// The main file's cached figures survive the merge, and a second read agrees.
	cached, err := r.claudeUsage.Read(path)
	if err != nil || len(cached.Models) != 2 || cached.Models[0].Name != opus && cached.Models[1].Name != opus {
		t.Fatalf("cached main figures = %+v, %v", cached, err)
	}
	if again := r.readUsage("claude", path); !reflect.DeepEqual(again.Cost, c) {
		t.Fatalf("second read = %+v, want %+v", again.Cost, c)
	}
	if solo := costOf(t, []string{replyLine("a", sonnet, 1, 0, 0, 0, 1)}, nil); solo.Cost.SubagentDollars != 0 {
		t.Fatalf("subagent dollars = %f without subagents", solo.Cost.SubagentDollars)
	}
}

func TestConversationUsageCostBreakdownCountsLongPromptReplies(t *testing.T) {
	long := replyLine("a", "claude-haiku-5-5", 150_000, 0, 0, 0, 1)
	short := replyLine("b", "claude-haiku-5-5", 10, 0, 0, 0, 1)
	if got := costOf(t, []string{long, short}, nil).Cost.LongPromptReplies; got != 1 {
		t.Fatalf("long prompt replies = %d, want 1", got)
	}
	if got := costOf(t, []string{short}, nil).Cost.LongPromptReplies; got != 0 {
		t.Fatalf("long prompt replies = %d, want 0", got)
	}
}

const compactLine = `{"type":"system","subtype":"compact_boundary"}`

func TestConversationUsageCountsAMessageRepeatedAcrossReadsOnce(t *testing.T) {
	config, m, path, sub := claudeUsageFixture(t)
	r := claudeReads(config)
	mainLines := []string{assistantLine("m1", 500)}
	subLines := []string{assistantLine("s1", 7)}
	writeLines(t, path, mainLines...)
	writeLines(t, sub, subLines...)
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 500 || got.Cost == nil || got.Cost.SubagentDollars <= 0 {
		t.Fatalf("first read = %+v", got)
	}

	// m1 held the first and peak figures, and a compaction splits its two lines.
	writeLines(t, path, append(mainLines, assistantLine("m2", 100), compactLine, assistantLine("m1", 50))...)
	writeLines(t, sub, append(subLines, assistantLine("s1", 9))...)
	got := r.ConversationUsage(m)
	if got == nil || got.FirstContext != 100 || got.PeakContext != 100 || got.ContextStale ||
		got.Cost == nil || got.Cost.SubagentDollars <= 0 {
		t.Fatalf("grown = %+v", got)
	}
	if fresh := claudeReads(config).ConversationUsage(m); !reflect.DeepEqual(got, fresh) {
		t.Fatalf("followed = %+v, one full read = %+v", got, fresh)
	}
}

func TestConversationUsageConcurrentReadsOfAGrowingFile(t *testing.T) {
	config, m, path, _ := claudeUsageFixture(t)
	r := claudeReads(config)
	writeLines(t, path, assistantLine("m0", 1))
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 20 {
				if r.ConversationUsage(m) == nil {
					t.Error("no usage")
				}
			}
		})
	}
	for i := 1; i <= 50; i++ {
		if _, err := fmt.Fprintln(file, assistantLine(fmt.Sprint("m", i/2), i)); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()

	got, fresh := r.ConversationUsage(m), claudeReads(config).ConversationUsage(m)
	if got == nil || !reflect.DeepEqual(got, fresh) {
		t.Fatalf("followed = %+v, one full read = %+v", got, fresh)
	}
}

func TestConversationUsageRefreshLimit(t *testing.T) {
	t.Parallel()
	working := wire.SessionStatus{State: wire.SessionWorking}
	cases := []struct {
		name   string
		after  time.Duration
		status wire.SessionStatus
		peak   int
	}{
		{"working inside the limit", 9 * time.Second, working, 10},
		{"working at the limit", 10 * time.Second, working, 20},
		{"idle", 0, wire.SessionStatus{State: wire.SessionIdle}, 20},
		{"blocked", 0, wire.SessionStatus{State: wire.SessionBlocked}, 20},
		{"exited", 0, wire.SessionStatus{State: wire.SessionExited}, 20},
		{"background task only", 0, wire.SessionStatus{State: wire.SessionWorking, Background: true}, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			config, m, path, _ := claudeUsageFixture(t)
			m.Status = working
			r := claudeReads(config)
			now := time.Unix(1000, 0)
			r.clock = func() time.Time { return now }
			writeLines(t, path, assistantLine("m1", 10))
			first := r.ConversationUsage(m)
			if first == nil || first.PeakContext != 10 {
				t.Fatalf("first read = %+v", first)
			}
			// A caller's writes must not reach the kept figures.
			*first.EstimatedCost = 999

			writeLines(t, path, assistantLine("m1", 10), assistantLine("m2", 20))
			now = now.Add(tc.after)
			m.Status = tc.status
			got := r.ConversationUsage(m)
			if got == nil || got.PeakContext != tc.peak {
				t.Fatalf("second read = %+v, want peak context %d", got, tc.peak)
			}
			if *got.EstimatedCost >= 999 {
				t.Fatalf("the caller changed the kept figures: %+v", got)
			}
		})
	}
}

func TestConversationUsageRefreshLimitReadsANewConversationAtOnce(t *testing.T) {
	t.Parallel()
	config, m, path, _ := claudeUsageFixture(t)
	m.Status.State = wire.SessionWorking
	r := claudeReads(config)
	writeLines(t, path, assistantLine("m1", 10))
	if got := r.ConversationUsage(m); got == nil || got.PeakContext != 10 {
		t.Fatalf("first conversation = %+v", got)
	}
	m.ConversationID = "019f7c18-0000-7382-a353-e80c020defdb"
	writeLines(t, filepath.Join(filepath.Dir(path), m.ConversationID+".jsonl"), assistantLine("m2", 20))
	if got := r.ConversationUsage(m); got == nil || got.PeakContext != 20 {
		t.Fatalf("new conversation = %+v", got)
	}
}

func TestConversationUsageRefreshLimitDoesNotKeepAFailedRead(t *testing.T) {
	t.Parallel()
	src := fakeSource{codexHome: t.TempDir()}
	path := filepath.Join(src.codexHome, "sessions", "rollout-"+testConv+".jsonl")
	writeLines(t, path, `{"type":"event_msg","payload":{"type":"task_started"}}`)
	r := newReads(src, chat.Config{})
	m := chat.Meta{ID: "s1", Harness: "codex", ConversationID: testConv, Status: wire.SessionStatus{State: wire.SessionWorking}}
	if got := r.ConversationUsage(m); got != nil {
		t.Fatalf("usage before a token count = %+v", got)
	}
	writeLines(t, path, `{"type":"event_msg","payload":{"type":"task_started"}}`, codexCountLine(100, 150))
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 100 {
		t.Fatalf("usage = %+v", got)
	}
}

func TestConversationUsageDropsIdleFiguresAndRebuildsTheSame(t *testing.T) {
	t.Parallel()
	config, m, path, sub := claudeUsageFixture(t)
	r := claudeReads(config)
	now := time.Unix(1000, 0)
	r.clock = func() time.Time { return now }
	writeLines(t, path, assistantLine("m1", 10))
	writeLines(t, sub, assistantLine("s1", 7))
	first := r.ConversationUsage(m)
	if first == nil || first.FirstContext != 10 || first.EstimatedCost == nil || first.Cost.SubagentDollars <= 0 {
		t.Fatalf("first read = %+v", first)
	}

	other := m
	other.ConversationID = "019f7c18-0000-7382-a353-e80c020defdb"
	writeLines(t, filepath.Join(filepath.Dir(path), other.ConversationID+".jsonl"), assistantLine("o1", 20))
	now = now.Add(transcript.IdleLimit + time.Second)
	if r.ConversationUsage(other) == nil {
		t.Fatal("no usage of the other conversation")
	}
	if got := r.keptUsage.Len(); got != 1 {
		t.Fatalf("kept figures of %d transcripts, want only the one just read", got)
	}
	if got := r.ConversationUsage(m); !reflect.DeepEqual(got, first) {
		t.Fatalf("rebuilt = %+v, first = %+v", got, first)
	}
}

func TestConversationUsageRefreshesSubagentsWithoutParentWrites(t *testing.T) {
	config := t.TempDir()
	m := chat.Meta{ID: "s1", Harness: "claude", Dir: testCwd, ConversationID: testConv}
	r := newReads(fakeSource{}, chat.Config{Env: []string{"CLAUDE_CONFIG_DIR=" + config}})
	path := filepath.Join(config, "projects", transcript.Slugify(testCwd), testConv+".jsonl")
	parent := `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":10,"cache_read_input_tokens":20,"cache_creation_input_tokens":30,"output_tokens":40}}}`
	writeLines(t, path, parent, `{"type":"system","subtype":"compact_boundary"}`)
	got := r.ConversationUsage(m)
	if got == nil || got.EstimatedCost == nil || got.Cost == nil || !got.ContextStale || got.Compactions != 1 {
		t.Fatalf("parent = %+v", got)
	}
	one := *got.EstimatedCost
	wantCost := func(got *wire.SessionUsage, replies, subagentReplies float64) bool {
		return got != nil && got.Cost != nil && math.Abs(*got.EstimatedCost-one*replies) < 1e-9 &&
			math.Abs(got.Cost.SubagentDollars-one*subagentReplies) < 1e-9
	}
	sub := filepath.Join(filepath.Dir(path), testConv, "subagents", "agent-a.jsonl")
	writeLines(t, sub, parent, parent)
	got = r.ConversationUsage(m)
	if !wantCost(got, 3, 2) {
		t.Fatalf("new subagent = %+v", got)
	}
	writeLines(t, sub, parent, parent, parent)
	got = r.ConversationUsage(m)
	if !wantCost(got, 4, 3) {
		t.Fatalf("updated subagent = %+v", got)
	}
	if got.FirstContext != 60 || got.PeakContext != 60 || !got.ContextStale || got.Scope != "conversation" {
		t.Fatalf("subagents changed parent context: %+v", got)
	}
	writeLines(t, path, parent, `{"type":"system","subtype":"compact_boundary"}`, parent)
	if got = r.ConversationUsage(m); got == nil || got.ContextStale {
		t.Fatalf("fresh parent = %+v", got)
	}
}
