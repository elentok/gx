package livereads

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/elentok/gx/server/sessions/chat"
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
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	data := `{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":100,"cached_input_tokens":60,"cache_write_input_tokens":10},"total_token_usage":{"input_tokens":300,"cached_input_tokens":200,"cache_write_input_tokens":20,"output_tokens":50,"reasoning_output_tokens":30,"total_tokens":350},"model_context_window":475000}}}`
	writeLines(t, path, data)
	r := newReads(src, chat.Config{})
	got := r.ConversationUsage(chat.Meta{ID: "s1", Harness: "codex", ConversationID: testConv})
	if got == nil {
		t.Fatal("no usage")
	}
	if got.Scope != "thread" || got.TotalTokens != 350 || got.InputTokens != 30 || got.FirstContext != 100 || got.ModelContextWindow != 475000 {
		t.Fatalf("usage = %+v", got)
	}
	if *got.Totals.InputTokens != 80 || *got.Totals.CacheReadTokens != 200 || *got.Totals.CacheCreationTokens != 20 || *got.Totals.OutputTokens != 50 || *got.Totals.ReasoningTokens != 30 {
		t.Fatalf("categories = %+v", got.Totals)
	}
	if got.MainTokens != nil || got.SubagentTokens != nil || got.EstimatedCost != nil {
		t.Fatalf("invented accounting: %+v", got)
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
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 100 || got.TotalTokens != 150 {
		t.Fatalf("usage = %+v", got)
	}

	// The first line keeps its length with another input: a reparse would show it.
	writeLines(t, path, codexCountLine(999, 150), codexCountLine(200, 400))
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 100 || got.TotalTokens != 400 || got.PeakContext != 200 {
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

const compactLine = `{"type":"system","subtype":"compact_boundary"}`

func TestConversationUsageCountsAMessageRepeatedAcrossReadsOnce(t *testing.T) {
	config, m, path, sub := claudeUsageFixture(t)
	r := claudeReads(config)
	mainLines := []string{assistantLine("m1", 500)}
	subLines := []string{assistantLine("s1", 7)}
	writeLines(t, path, mainLines...)
	writeLines(t, sub, subLines...)
	if got := r.ConversationUsage(m); got == nil || got.FirstContext != 500 || got.TotalTokens != 509 {
		t.Fatalf("first read = %+v", got)
	}

	// m1 held the first and peak figures, and a compaction splits its two lines.
	writeLines(t, path, append(mainLines, assistantLine("m2", 100), compactLine, assistantLine("m1", 50))...)
	writeLines(t, sub, append(subLines, assistantLine("s1", 9))...)
	got := r.ConversationUsage(m)
	if got == nil || got.FirstContext != 100 || got.PeakContext != 100 || got.ContextStale ||
		got.TotalTokens != 162 || *got.SubagentTokens != 10 {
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

func TestConversationUsageRefreshesSubagentsWithoutParentWrites(t *testing.T) {
	config := t.TempDir()
	m := chat.Meta{ID: "s1", Harness: "claude", Dir: testCwd, ConversationID: testConv}
	r := newReads(fakeSource{}, chat.Config{Env: []string{"CLAUDE_CONFIG_DIR=" + config}})
	path := filepath.Join(config, "projects", transcript.Slugify(testCwd), testConv+".jsonl")
	parent := `{"type":"assistant","timestamp":"2026-01-01T00:00:00Z","message":{"model":"claude-sonnet-4-5","usage":{"input_tokens":10,"cache_read_input_tokens":20,"cache_creation_input_tokens":30,"output_tokens":40}}}`
	writeLines(t, path, parent, `{"type":"system","subtype":"compact_boundary"}`)
	got := r.ConversationUsage(m)
	if got == nil || got.TotalTokens != 100 || !got.ContextStale || got.Compactions != 1 {
		t.Fatalf("parent = %+v", got)
	}
	sub := filepath.Join(filepath.Dir(path), testConv, "subagents", "agent-a.jsonl")
	writeLines(t, sub, parent, parent)
	got = r.ConversationUsage(m)
	if got == nil || got.TotalTokens != 300 || *got.MainTokens != 100 || *got.SubagentTokens != 200 {
		t.Fatalf("new subagent = %+v", got)
	}
	writeLines(t, sub, parent, parent, parent)
	got = r.ConversationUsage(m)
	if got == nil || got.TotalTokens != 400 || *got.Totals.InputTokens != 40 || *got.Totals.OutputTokens != 160 {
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
