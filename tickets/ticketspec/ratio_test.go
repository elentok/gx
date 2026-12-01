package ticketspec

import (
	"testing"
	"time"

	"github.com/elentok/gx/tickets"
)

// judged is a counted ticket of harness whose work is ratio times its plain
// estimate of 10,000, done day days after the epoch.
func judged(harness string, ratio float64, day int) tickets.Ticket {
	const plain = 10_000
	return tickets.Ticket{
		Status: "done", Type: "implement", JudgeHarness: harness, PlainEstimate: plain,
		PrefixTokens: 40_000, ActualContextWindow: 40_000 + int(ratio*plain),
		DoneAt: time.Unix(0, 0).Add(time.Duration(day) * 24 * time.Hour),
	}
}

func many(n int, harness string, ratio float64, firstDay int) []tickets.Ticket {
	var out []tickets.Ticket
	for i := range n {
		out = append(out, judged(harness, ratio, firstDay+i))
	}
	return out
}

func TestJudgeRatio(t *testing.T) {
	t.Parallel()
	commitless := judged("claude", 9, 1)
	commitless.Commitless = true
	notJudged := judged("claude", 9, 2)
	notJudged.PlainEstimate = 0
	tests := []struct {
		name    string
		all     []tickets.Ticket
		harness string
		want    float64
	}{
		{"no samples, claude start", nil, "claude", 1.49},
		{"no samples, codex start", nil, "codex", 2.05},
		{"nine samples keep the start", many(9, "claude", 3, 1), "claude", 1.49},
		{"ten samples are measured", many(10, "claude", 3, 1), "claude", 3},
		{"harnesses never mix", append(many(10, "claude", 3, 1), many(10, "codex", 5, 1)...), "codex", 5},
		{"another harness adds no samples", many(10, "claude", 3, 1), "codex", 2.05},
		{"commitless and unjudged tickets are skipped", append(many(9, "claude", 3, 1), commitless, notJudged), "claude", 1.49},
		{
			"only the newest 50 count",
			append(many(40, "claude", 1, 1), many(50, "claude", 4, 100)...), "claude", 4,
		},
		{
			"the median of the last 50",
			append(many(50, "claude", 1, 1), many(26, "claude", 4, 100)...), "claude", 4,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := JudgeRatio(tt.all, tt.harness); got != tt.want {
				t.Errorf("JudgeRatio = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMaxPartPlainAndRealWork(t *testing.T) {
	t.Parallel()
	if got := MaxPartPlain(1.49); got != 40_268 {
		t.Errorf("MaxPartPlain(1.49) = %d, want 40268", got)
	}
	if got := RealWork(10_000, 1.49); got != 14_900 {
		t.Errorf("RealWork = %d, want 14900", got)
	}
}
