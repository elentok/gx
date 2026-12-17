package servertest

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/tickets/schema"
)

func writeAndRead(t *testing.T, opts TicketOpts) string {
	t.Helper()
	store := t.TempDir()
	if err := WriteTicketFile(store, "proj", "epic", "07", "the-slug", opts); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store, "proj", "epic", "issues", "07-the-slug.md"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWriteTicketFile_AllFieldsGolden(t *testing.T) {
	opts := TicketOpts{
		Type:                  "code-review",
		Parent:                "proj:epic/01",
		BlockedBy:             []string{"02", "03"},
		Base:                  "main",
		Status:                "claimed", // ignored: PauseReason wins
		Agent:                 "claude",
		PauseReason:           "model-mismatch",
		ModelRan:              "sonnet",
		ModelExpected:         "opus",
		Category:              "bug",
		OriginalAddress:       "old:epic/09",
		Unique:                "dedupe-key",
		ScheduledFor:          "2026-01-06T10:00:00Z",
		CreatedAt:             "2026-01-05T10:00:00Z",
		ClaimedAt:             "2026-01-02T10:00:00Z",
		DoneAt:                "2026-01-03T10:00:00Z",
		CancelledAt:           "2026-01-04T10:00:00Z",
		ElapsedTime:           321,
		LongTicketTurns:       44,
		TotalTokens:           123456,
		ActualCost:            1.25,
		SessionIDs:            []string{"sess-a", "sess-b"},
		Launch:                []schema.LaunchStamp{{ClaimedAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), TotalMs: 1, WorktreeMs: 2, DepsMs: 3, AgentMs: 4, PromptMs: 5}},
		Result:                "All done.",
		Commitless:            true,
		Verified:              []schema.VerifiedEntry{{Story: "s1", Verdict: "pass", Commit: "abc123"}},
		Stories:               []string{"s1", "s2"},
		ActualContextWindow:   5000,
		PrefixTokens:          600,
		ExpectedContextWindow: 7000,
		PlainEstimate:         8000,
		JudgeHarness:          "harness-x",
		SourceEpics:           []string{"proj:src"},
		Title:                 "The Title",
		CurrentJudge:          "judge-1",
		JudgeState:            "judging",
		JudgeResult:           "kept",
		Sections:              "## Extra\n\nbody text\n",
	}
	const golden = `---
id: "07"
status: paused
pause_reason: model-mismatch
type: code-review
model_ran: sonnet
model_expected: opus
parent: "proj:epic/01"
blocked_by: ["02", "03"]
base: main
agent: claude
category: bug
original_address: old:epic/09
unique: dedupe-key
claimed_at: 2026-01-02T10:00:00Z
done_at: 2026-01-03T10:00:00Z
cancelled_at: 2026-01-04T10:00:00Z
created_at: 2026-01-05T10:00:00Z
scheduled_for: 2026-01-06T10:00:00Z
elapsed_time: 321
commitless: true
actual_context_window: 5000
prefix_tokens: 600
expected_context_window: 7000
plain_estimate: 8000
judge_harness: harness-x
source_epics: [proj:src]
long_ticket_turns: 44
total_tokens: 123456
actual_cost: 1.25
session_ids: [sess-a, sess-b]
launch:
  - claimed_at: 2026-01-02T03:04:05Z
    total_ms: 1
    worktree_ms: 2
    deps_ms: 3
    agent_ms: 4
    prompt_ms: 5
current_judge: judge-1
judge_state: judging
judge_result: kept
---

# The Title

## Result

All done.

## Extra

body text

## Stories

- s1
- s2

## Verified

- s1 — pass @ abc123
`
	if got := writeAndRead(t, opts); got != golden {
		t.Errorf("golden mismatch, got:\n%s", got)
	}
}

func TestTicketFrontMatter_BuildsTheBlockTheWriterPrefixes(t *testing.T) {
	opts := TicketOpts{Type: "grilling", Parent: "proj:epic/01", Category: "bug", DoneAt: "2026-01-06T10:00:00Z", TotalTokens: 5, ActualCost: 0.5}
	const want = "---\nid: \"07\"\nstatus: open\ntype: grilling\nparent: \"proj:epic/01\"\ncategory: bug\ndone_at: 2026-01-06T10:00:00Z\ntotal_tokens: 5\nactual_cost: 0.5\n---\n"
	if got := TicketFrontMatter("07", opts); got != want {
		t.Fatalf("front matter %q, want %q", got, want)
	}
	if got := writeAndRead(t, opts); got != want+"\n# the-slug\n" {
		t.Fatalf("file %q is not the builder text plus body", got)
	}
}

func TestWriteTicketFile_DefaultsGolden(t *testing.T) {
	const golden = "---\nid: \"07\"\nstatus: open\ntype: implement\n---\n\n# the-slug\n"
	for name, opts := range map[string]TicketOpts{"empty": {}, "status only": {Status: "open"}} {
		if got := writeAndRead(t, opts); got != golden {
			t.Errorf("%s: got %q, want %q", name, got, golden)
		}
	}
}
