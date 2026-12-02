package metrics

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/tickets/ticketspec"
)

func TestLiveOverrun(t *testing.T) {
	const prefix, peak, budget = 10_000, 60_000, 20_000
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		ids      []string
		expected int
		wantWork int // 0: no overrun
	}{
		{"work is a session's peak minus its prefix", []string{"sess-1"}, budget, peak - prefix},
		{"an earlier session over the budget is reported", []string{"sess-1", "small"}, budget, peak - prefix},
		{"exactly twice the budget is not over", []string{"sess-1"}, (peak - prefix) / 2, 0},
		{"a resumed session takes the fallback prefix", []string{"sess-1", "sess-1"}, 1_000, peak - ticketspec.FallbackPrefixTokens},
		{"no budget", []string{"sess-1"}, 0, 0},
		{"no session", nil, budget, 0},
		{"missing transcript of the newest session", []string{"sess-1", "gone"}, budget, peak - prefix},
		{"no readable transcript", []string{"gone"}, budget, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, cwd, homes := stampTotalsFixture(t, "[]")
			fixture.WriteFakeTranscript(t, homes.Claude, cwd, "sess-1", start,
				[3]any{"claude-sonnet-5", prefix, 0}, [3]any{"claude-sonnet-5", peak, 0})
			fixture.WriteFakeTranscript(t, homes.Claude, cwd, "small", start, [3]any{"claude-sonnet-5", prefix, 0})

			got, over := LiveOverrun(homes, cwd, tt.ids, tt.expected)

			if over != (tt.wantWork > 0) || got.Work != tt.wantWork {
				t.Errorf("LiveOverrun = %+v, %v; want work %d", got, over, tt.wantWork)
			}
		})
	}
}

func TestLiveOverrun_CodexSession(t *testing.T) {
	_, cwd, homes := stampTotalsFixture(t, "[]")
	rollout := filepath.Join(homes.Codex, "sessions", "rollout-sess-codex.jsonl")
	if err := fixture.WriteCodexSessionMeta(rollout, 0, "sess-codex", cwd); err != nil {
		t.Fatal(err)
	}
	for line, context := range []int{500, 90_000} {
		if err := fixture.WriteCodexUsageLine(rollout, line+1, context, context); err != nil {
			t.Fatal(err)
		}
	}

	got, over := LiveOverrun(homes, cwd, []string{"sess-codex"}, 100)

	if !over || got.Work != 89_500 {
		t.Errorf("LiveOverrun = %+v, %v; want an overrun with work 89500", got, over)
	}
}

func TestOverrunString(t *testing.T) {
	got := Overrun{Work: 96699, Expected: 40000}.String()
	if want := "work 96699 of 40000 expected (2.4x)"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
