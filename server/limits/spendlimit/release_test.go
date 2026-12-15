package spendlimit_test

import (
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/servertest"
	swire "github.com/elentok/gx/server/wire/spendlimit"
)

func TestMoreRoom(t *testing.T) {
	t.Parallel()
	start := &swire.SpendLimit{Used: 100, Limit: 250, PeriodKey: 3}
	with := func(f func(*swire.SpendLimit)) *swire.SpendLimit {
		c := *start
		f(&c)
		return &c
	}
	tests := []struct {
		name       string
		start, now *swire.SpendLimit
		want       bool
	}{
		{"limit removed", start, nil, true},
		{"reached with a higher limit", start, with(func(c *swire.SpendLimit) { c.Limit, c.Used, c.Reached = 300, 300, true }), false},
		{"same numbers", start, with(func(*swire.SpendLimit) {}), false},
		{"higher limit", start, with(func(c *swire.SpendLimit) { c.Limit = 300 }), true},
		{"lower limit", start, with(func(c *swire.SpendLimit) { c.Limit = 200 }), false},
		{"new period key", start, with(func(c *swire.SpendLimit) { c.PeriodKey = 4 }), true},
		{"lower used", start, with(func(c *swire.SpendLimit) { c.Used = 50 }), true},
		{"higher used", start, with(func(c *swire.SpendLimit) { c.Used = 150 }), false},
		{"no numbers at hold start, limit removed", nil, nil, false},
		{"no numbers at hold start, higher limit", nil, with(func(c *swire.SpendLimit) { c.Limit = 300 }), false},
	}
	for _, tc := range tests {
		if got := spendlimit.MoreRoom(tc.start, tc.now); got != tc.want {
			t.Errorf("%s: MoreRoom = %v, want %v", tc.name, got, tc.want)
		}
	}
}

const (
	labelA = "epic-a-iter-01"
	// holdQuiet outlasts the 1 s release poll of the run loop.
	holdQuiet = 2 * time.Second

	periodRoom = "Spend limit: $100.00 / $250 spent this month (40%) · resets Jan 1, 2099 at 12am (UTC)"
	noLimit    = "Spend (UTC): $1.00 today"
)

// refuse makes the fake agent hit a rate limit that resets in an hour and waits
// until the server holds the run.
func (r *gateRig) refuse(t *testing.T, label string) {
	t.Helper()
	r.pty.SetRateLimit(label, time.Now().Add(time.Hour).UTC().Truncate(time.Second))
	r.pty.SetState(label, agentrunner.StateDone, "")
	servertest.WaitFor(t, 10*time.Second, "the run is held", func() bool {
		return len(r.Server.Registry().RateLimitedRuns()) == 1
	})
}

// heldAt starts a rig whose first reading is first, runs the claude ticket and
// refuses it.
func heldAt(t *testing.T, first string) *gateRig {
	t.Helper()
	r := startGateRig(t)
	r.say(t, noReport, first)
	r.refresh(t)
	r.queue(t, "proj:epic-a/01", "claude")
	servertest.WaitFor(t, 10*time.Second, "the claude ticket claims", r.claimed)
	r.refuse(t, labelA)
	return r
}

func (r *gateRig) continues(label string) int { return len(r.pty.Prompts(label)) - 1 }

func (r *gateRig) wantContinued(t *testing.T) {
	t.Helper()
	servertest.WaitFor(t, 10*time.Second, "the run gets continue", func() bool { return r.continues(labelA) == 1 })
}

// quiet waits past the release poll so a missing continue can be asserted.
func quiet() { time.Sleep(holdQuiet) }

func (r *gateRig) wantHeld(t *testing.T) {
	t.Helper()
	quiet()
	if n := r.continues(labelA); n != 0 {
		t.Errorf("continue prompts = %d, want the run held", n)
	}
	if len(r.Server.Registry().RateLimitedRuns()) != 1 {
		t.Error("the run is no longer counted as rate-limited")
	}
}

func TestRelease_ReadingWithMoreRoomContinuesTheRun(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		next func(r *gateRig, t *testing.T)
	}{
		{"higher limit", func(r *gateRig, t *testing.T) {
			r.say(t, noReport, "Spend limit: $100.00 / $300 spent this month (33%) · resets Jan 1, 2099 at 12am (UTC)")
		}},
		{"new period", func(r *gateRig, t *testing.T) {
			r.say(t, noReport, "Spend limit: $100.00 / $250 spent this month (40%) · resets Jan 1, 2100 at 12am (UTC)")
		}},
		{"lower used", func(r *gateRig, t *testing.T) {
			r.say(t, noReport, "Spend limit: $50.00 / $250 spent this month (20%) · resets Jan 1, 2099 at 12am (UTC)")
		}},
		{"no limit line", func(r *gateRig, t *testing.T) { r.say(t, noReport, noLimit) }},
		{"usage report", func(r *gateRig, t *testing.T) {
			r.say(t, map[string]any{"type": "assistant", "usage_report": map[string]any{"rate_limits": map[string]any{
				"limits": []any{map[string]any{"kind": "session", "percent": 12.0,
					"resets_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}}}, periodRoom)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := heldAt(t, periodRoom)
			tc.next(r, t)
			r.refresh(t)
			r.wantContinued(t)
		})
	}
}

// Large: an override of a reached limit could fail to release the run, which needs the live server and a real worker.
func TestRelease_OverrideOfAReachedLimitContinuesTheRun(t *testing.T) {
	t.Parallel()
	r := heldAt(t, periodRoom)
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	r.wantHeld(t)
	if res := r.override(t, "claude"); res.Refused || !res.Spend {
		t.Fatalf("override = %+v, want the spend lift", res)
	}
	r.wantContinued(t)
}

// Large: a hold could be released on the same numbers, a failed reading, a refused override or no limit, which needs the live server.
func TestRelease_HeldCases(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		first string
		then  func(r *gateRig, t *testing.T)
	}{
		{"same numbers", periodRoom, func(r *gateRig, t *testing.T) { r.say(t, noReport, periodRoom); r.refresh(t) }},
		{"failed reading", periodRoom, func(r *gateRig, t *testing.T) { r.say(t, noReport, "no spend line"); r.refresh(t) }},
		{"refused override", periodRoom, func(r *gateRig, t *testing.T) { r.wantNotGated(t, "claude") }},
		{"never had a limit", noLimit, func(r *gateRig, t *testing.T) { r.say(t, noReport, room); r.refresh(t) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := heldAt(t, tc.first)
			tc.then(r, t)
			r.wantHeld(t)
		})
	}
}

// Large: a refused run could stay held after new numbers, which needs the live server.
func TestRelease_RefusedAgainIsHeldWithNewNumbers(t *testing.T) {
	t.Parallel()
	r := heldAt(t, periodRoom)
	higher := "Spend limit: $100.00 / $300 spent this month (33%) · resets Jan 1, 2099 at 12am (UTC)"
	r.say(t, noReport, higher)
	r.refresh(t)
	r.wantContinued(t)
	servertest.WaitFor(t, 10*time.Second, "the hold ends", func() bool { return len(r.Server.Registry().RateLimitedRuns()) == 0 })

	r.refuse(t, labelA)
	r.refresh(t)
	quiet()
	if n := r.continues(labelA); n != 1 {
		t.Errorf("continue prompts = %d after an unchanged reading, want 1", n)
	}

	r.say(t, noReport, "Spend limit: $100.00 / $400 spent this month (25%) · resets Jan 1, 2099 at 12am (UTC)")
	r.refresh(t)
	servertest.WaitFor(t, 10*time.Second, "the second hold is released", func() bool { return r.continues(labelA) == 2 })
}

// Large: release could compare against the wrong numbers, which needs the live server over time.
func TestRelease_NumbersAreThoseOfTheHoldStart(t *testing.T) {
	t.Parallel()
	r := heldAt(t, periodRoom)
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	r.wantHeld(t)
	r.say(t, noReport, "Spend limit: $250.00 / $300 spent this month (83%) · resets Jan 1, 2099 at 12am (UTC)")
	r.refresh(t)
	r.wantContinued(t)
}

// Large: a codex run could be released by a reading, which needs the live server.
func TestRelease_CodexRunIsNeverReleasedByAReading(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	r.say(t, noReport, periodRoom)
	r.refresh(t)
	r.queue(t, "proj:epic-b/01", "codex")
	servertest.WaitFor(t, 10*time.Second, "the codex ticket claims", func() bool { return len(r.pty.Prompts("epic-b-iter-01")) > 0 })
	r.refuse(t, "epic-b-iter-01")
	r.say(t, noReport, noLimit)
	r.refresh(t)
	quiet()
	if n := len(r.pty.Prompts("epic-b-iter-01")); n != 1 {
		t.Errorf("codex prompts = %d, want the run held", n)
	}
}
