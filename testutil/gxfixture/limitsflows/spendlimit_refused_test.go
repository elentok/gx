package limitsflows

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spendlimitseed"
)

const (
	limitedTicket = "demo:limited-epic/01"
	waitingTicket = "demo:waiting-epic/01"
)

// startRefused starts the refused shape and checks what the ticket promises
// about it: the limit is at 100%, one session is held as rate-limited and the
// other waits with the spend verdict.
func startRefused(t *testing.T) *timed {
	t.Helper()
	f := startReading(t, "spend-limit", "--shape", "refused")
	out := f.Output.LimitsTimed
	if out.PromptLog == "" || out.RefuseFile == "" {
		t.Fatalf("output has no prompt_log and refuse_file: %+v", out)
	}
	sum := f.summary(t)
	if s := sum.SpendLimit; s == nil || s.Used != 250 || s.Limit != 250 || s.Percent != 100 || s.ResetsAt <= time.Now().Unix() {
		t.Errorf("spend limit %+v, want 250 of 250 (100%%) with a future reset", s)
	}
	if sum.Spend.Today != spendlimitseed.GxSpendToday {
		t.Errorf("spend today %v, want %v", sum.Spend.Today, spendlimitseed.GxSpendToday)
	}
	if got := f.explain(t, limitedTicket); !strings.Contains(got, "rate-limited") {
		t.Errorf("explain %s:\n%s\nwant rate-limited", limitedTicket, got)
	}
	got := f.explain(t, waitingTicket)
	if !strings.Contains(got, "Claude usage: 100% of the spend limit, resets ") || strings.Contains(got, "rate-limited") {
		t.Errorf("explain %s:\n%s\nwant the spend verdict and not rate-limited", waitingTicket, got)
	}
	return f
}

func (f *timed) explain(t *testing.T, addr string) string {
	t.Helper()
	return f.Gx(t, "server", "tickets", "explain", addr)
}

// continues is how many `continue` prompts the sessions received.
func (f *timed) continues(t *testing.T) int {
	t.Helper()
	data, err := os.ReadFile(f.Output.LimitsTimed.PromptLog)
	if err != nil {
		return 0
	}
	n := 0
	for line := range strings.Lines(string(data)) {
		var p struct{ Text string }
		if err := json.Unmarshal([]byte(line), &p); err != nil {
			t.Fatalf("prompt log line %q: %v", line, err)
		}
		if p.Text == "continue" {
			n++
		}
	}
	return n
}

func TestSpendLimitRefused_ReleasedByRoom(t *testing.T) {
	t.Parallel()
	f := startRefused(t)

	f.control(t, gateway(strings.Replace(spendlimitseed.Text("hold", time.Now()), "$250.00 / $250.00", "$250.00 / $300.00", 1)))
	f.Gx(t, "usage", "refresh")
	testutil.WaitFor(t, readWait, "continue in the prompt log", func() bool { return f.continues(t) == 1 })
	testutil.WaitFor(t, readWait, "no usage verdict and no rate-limited", func() bool {
		got := f.explain(t, waitingTicket)
		return !strings.Contains(got, "Claude usage:") && !strings.Contains(got, "rate-limited")
	})
}

func TestSpendLimitRefused_RefusedAgainAfterOverride(t *testing.T) {
	t.Parallel()
	f := startRefused(t)

	if err := os.WriteFile(f.Output.LimitsTimed.RefuseFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if out := f.Gx(t, "usage", "override", "claude"); !strings.Contains(strings.ToLower(out), "spend limit") {
		t.Errorf("override output %q does not name the spend limit", out)
	}
	testutil.WaitFor(t, readWait, "continue in the prompt log", func() bool { return f.continues(t) == 1 })
	testutil.WaitFor(t, readWait, "rate-limited and not the spend verdict", func() bool {
		got := f.explain(t, waitingTicket)
		return strings.Contains(got, "rate-limited") && !strings.Contains(got, "of the spend limit")
	})

	out, _ := f.TryGx(t, "usage", "override", "claude", "--json")
	var res wire.UsageOverrideResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("override output %q: %v", out, err)
	}
	if !res.Refused || res.Reason != wire.ReasonNotGated {
		t.Errorf("second override %+v, want refused with %q", res, wire.ReasonNotGated)
	}
}
