package chat

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/server/wire"
)

// countedRollouts is a Chat over an empty Codex home that counts rollout
// lookups and remembers misses.
func countedRollouts(t *testing.T) (c *Chat, plain string, lookups *int) {
	t.Helper()
	src := newFakeSource()
	src.codexHome = t.TempDir()
	c = New(Deps{Config: Config{TranscriptMissTTL: time.Hour}, Source: src, Log: slog.New(slog.DiscardHandler)})
	lookups = new(int)
	c.rolloutPath = func(home, id string) (string, bool, error) {
		*lookups++
		return codexsession.RolloutPathIn(home, id)
	}
	return c, filepath.Join(src.codexHome, "sessions", "2026", "01", "01", "rollout-2026-01-01T10-00-00-"+testConv+".jsonl"), lookups
}

const modelTurn = `{"type":"turn_context","payload":{"model":"gpt-5"}}`

func TestReportedCodex_LooksUpAgainOnlyWhenTheRolloutMovesOrGoes(t *testing.T) {
	t.Parallel()
	c, path, lookups := countedRollouts(t)
	writeLines(t, path, modelTurn)
	m := Meta{ID: "s1", Harness: "codex", ConversationID: testConv, Model: "saved"}
	read := func(wantModel string, wantLookups int) {
		t.Helper()
		for range 3 {
			if turn, _ := c.ReportedCodex(m); turn.Model != wantModel {
				t.Fatalf("model = %q, want %q", turn.Model, wantModel)
			}
		}
		if *lookups != wantLookups {
			t.Fatalf("rollout lookups = %d, want %d", *lookups, wantLookups)
		}
	}

	read("gpt-5", 1)
	moved := filepath.Join(filepath.Dir(path), "rollout-2026-01-02T10-00-00-"+testConv+".jsonl")
	if err := os.Rename(path, moved); err != nil {
		t.Fatal(err)
	}
	read("gpt-5", 2)
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	read("saved", 3)
}

func TestReportedCodex_MissingRolloutOfAnExitedSessionBacksOff(t *testing.T) {
	t.Parallel()
	c, _, lookups := countedRollouts(t)
	m := Meta{ID: "s1", Harness: "codex", ConversationID: testConv}
	m.Status.State = wire.SessionExited

	for range 3 {
		c.ReportedCodex(m)
	}
	if *lookups != 1 {
		t.Fatalf("rollout lookups = %d, want 1", *lookups)
	}
}

func TestCodexRollout_FindsARolloutThatAppearedAfterAMiss(t *testing.T) {
	t.Parallel()
	c, path, _ := countedRollouts(t)
	m := Meta{ID: "s1", Harness: "codex", ConversationID: testConv}
	c.ReportedCodex(m)
	writeLines(t, path, modelTurn)

	if got, ok := c.CodexRollout(m); !ok || got != path {
		t.Fatalf("CodexRollout = %q, %v, want %q", got, ok, path)
	}
}

func TestReportedCodex_OneRolloutLookupForModelEffortAndTokens(t *testing.T) {
	t.Parallel()
	src := newFakeSource()
	src.codexHome = t.TempDir()
	path := filepath.Join(src.codexHome, "sessions", "rollout-"+testConv+".jsonl")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	rollout := `{"type":"turn_context","payload":{"model":"gpt-5","effort":"high"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"last_token_usage":{"input_tokens":120000}}}}
`
	if err := os.WriteFile(path, []byte(rollout), 0o644); err != nil {
		t.Fatal(err)
	}
	wantTokens, ok, err := codexsession.ReadContextTokens(path)
	if err != nil || !ok || wantTokens == 0 {
		t.Fatalf("fixture has no context reading: %d, %v, %v", wantTokens, ok, err)
	}

	lookups := 0
	c := New(Deps{Source: src, Log: slog.New(slog.DiscardHandler)})
	c.rolloutPath = func(home, id string) (string, bool, error) {
		lookups++
		return codexsession.RolloutPathIn(home, id)
	}
	m := Meta{ID: "s1", Harness: "codex", ConversationID: testConv}

	turn, tokens := c.ReportedCodex(m)
	if turn.Model != "gpt-5" || turn.Effort != "high" || tokens != wantTokens {
		t.Fatalf("ReportedCodex = %+v, %d, want gpt-5/high, %d", turn, tokens, wantTokens)
	}
	if lookups != 1 {
		t.Fatalf("rollout lookups = %d, want 1", lookups)
	}
	if model, got := c.ReportedModelAndContext(m); model != "gpt-5" || got != wantTokens {
		t.Fatalf("ReportedModelAndContext = %q, %d", model, got)
	}
}
