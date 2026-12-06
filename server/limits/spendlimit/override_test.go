package spendlimit_test

import (
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
)

const (
	moreRoom   = "Spend limit: $250.00 / $300 spent this month (83%) · resets Jan 1, 2099 at 12am (UTC)"
	nextPeriod = "Spend limit: $250.00 / $250 spent this month (100%) · resets Jan 1, 2100 at 12am (UTC)"
	notGated   = "no Claude usage window is at its limit"
)

func (r *gateRig) override(t *testing.T, harness string) wire.UsageOverrideResult {
	t.Helper()
	res, err := r.Client.Admin.UsageOverride(r.ctx, harness)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (r *gateRig) wantNotGated(t *testing.T, harness string) {
	t.Helper()
	if res := r.override(t, harness); !res.Refused || res.Reason != wire.ReasonNotGated {
		t.Fatalf("%s override = %+v, want not-gated", harness, res)
	}
}

func (r *gateRig) heldRig(t *testing.T, text string) {
	t.Helper()
	r.say(t, noReport, text)
	r.refresh(t)
	r.queue(t, "proj:epic-a/01", "claude")
	r.waitVerdict(t, prefix+"100% of the spend limit, resets "+reset2099.Format(time.RFC3339))
}

func TestSpendOverride_LiftsOnceAndSecondIsRefused(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	r.heldRig(t, reachedReset)
	res := r.override(t, "claude")
	if res.Refused || !res.Spend || !res.SpendUntil.Equal(reset2099) || len(res.Windows) != 0 {
		t.Fatalf("override = %+v, want the spend lift until %s", res, reset2099)
	}
	servertest.WaitFor(t, 10*time.Second, "the claude ticket claims", r.claimed)
	if ex, err := r.Client.Reads.Explain(r.ctx, "proj:epic-a/01"); err != nil || strings.Contains(ex.Verdict, "spend limit") {
		t.Errorf("verdict after override = %q, %v", ex.Verdict, err)
	}
	if again := r.override(t, "claude"); !again.Refused || again.Reason != wire.ReasonNotGated || again.Message != notGated {
		t.Errorf("second override = %+v", again)
	}
}

func TestSpendOverride_RefusesWhenNothingGates(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"below the limit": room,
		"past the reset":  "Spend limit: $100.00 / $100.00 spent this month (100%) · resets Jan 1, 2020 at 12am (UTC)",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startGateRig(t)
			r.say(t, noReport, text)
			r.refresh(t)
			r.wantNotGated(t, "claude")
		})
	}
}

func TestSpendOverride_SurvivesRestart(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	if res := r.override(t, "claude"); res.Refused {
		t.Fatalf("override = %+v", res)
	}
	r.Restart(t)
	r.wantNotGated(t, "claude")
	r.queue(t, "proj:epic-a/01", "claude")
	servertest.WaitFor(t, 10*time.Second, "the claude ticket claims", r.claimed)
}

func TestSpendOverride_EndsOnAChangedLimitPeriodOrClearedReading(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		after func(*gateRig, *testing.T)
	}{
		{"new amount", func(r *gateRig, t *testing.T) {
			r.say(t, noReport, moreRoom)
			r.refresh(t)
			r.say(t, noReport, reachedReset)
		}},
		{"new period", func(r *gateRig, t *testing.T) {
			r.say(t, noReport, nextPeriod)
			r.refresh(t)
			r.say(t, noReport, reachedReset)
		}},
		{"no limit line", func(r *gateRig, t *testing.T) {
			r.say(t, noReport, "Spend (UTC): $1.00 today")
			r.refresh(t)
			r.say(t, noReport, reachedReset)
		}},
		{"usage report", func(r *gateRig, t *testing.T) {
			r.say(t, map[string]any{"type": "assistant", "usage_report": map[string]any{"rate_limits": map[string]any{
				"limits": []any{map[string]any{"kind": "session", "percent": 12.0,
					"resets_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)}}}}}, reachedReset)
			r.refresh(t)
			r.say(t, noReport, reachedReset)
		}},
		{"no claude program", func(r *gateRig, t *testing.T) {
			r.noClaude.Store(true)
			r.refresh(t)
			r.noClaude.Store(false)
			r.say(t, noReport, reachedReset)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := startGateRig(t)
			r.say(t, noReport, reachedReset)
			r.refresh(t)
			if res := r.override(t, "claude"); res.Refused {
				t.Fatalf("override = %+v", res)
			}
			tc.after(r, t)
			r.refresh(t)
			r.queue(t, "proj:epic-a/01", "claude")
			r.waitVerdict(t, prefix+"100% of the spend limit, resets "+reset2099.Format(time.RFC3339))
			if r.claimed() {
				t.Error("claimed with the hold back on")
			}
		})
	}
}

func TestSpendOverride_KeepsThroughFailedNoResetAndOverReadings(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"failed reading": "no spend line in this text",
		"no reset time":  reached,
		"used over":      "Spend limit: $260.00 / $250 spent this month (104%) · resets Jan 1, 2099 at 12am (UTC)",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := startGateRig(t)
			r.say(t, noReport, reachedReset)
			r.refresh(t)
			if res := r.override(t, "claude"); res.Refused {
				t.Fatalf("override = %+v", res)
			}
			r.say(t, noReport, text)
			r.refresh(t)
			r.wantNotGated(t, "claude")
			r.queue(t, "proj:epic-a/01", "claude")
			servertest.WaitFor(t, 10*time.Second, "the claude ticket claims", r.claimed)
		})
	}
}

func TestSpendOverride_CodexLeavesTheHoldOn(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	r.heldRig(t, reachedReset)
	r.wantNotGated(t, "codex")
	r.waitVerdict(t, prefix+"100% of the spend limit, resets "+reset2099.Format(time.RFC3339))
	if r.claimed() {
		t.Error("claimed after a codex override")
	}
}

func TestSpendOverride_LiftsWindowAndSpendTogether(t *testing.T) {
	t.Parallel()
	rec := nativerunner.UsageRecord{SeenAt: time.Now(),
		FiveHour: &nativerunner.UsageWindow{UsedPercentage: 98, ResetsAt: time.Now().Add(time.Hour).Unix()}}
	r := startGateRig(t, rigs.WithUsageSample(t, rec))
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	res := r.override(t, "claude")
	if res.Refused || !res.Spend || len(res.Windows) != 1 || res.Windows[0] != "5-hour" {
		t.Fatalf("override = %+v, want the window and the spend lift", res)
	}
}

func TestSpendOverride_SummaryMarksOverridden(t *testing.T) {
	t.Parallel()
	r := startGateRig(t)
	overridden := func() bool {
		b := r.summary(t).SpendLimit
		return b != nil && b.Overridden
	}
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	if overridden() {
		t.Error("overridden before the override")
	}
	r.override(t, "claude")
	if !overridden() {
		t.Error("not overridden after the override")
	}
	r.say(t, noReport, moreRoom)
	r.refresh(t)
	if overridden() {
		t.Error("overridden after the limit changed")
	}
	r.say(t, noReport, "Spend limit: $100.00 / $100.00 spent this month (100%) · resets Jan 1, 2020 at 12am (UTC)")
	r.refresh(t)
	if overridden() {
		t.Error("overridden while waiting")
	}
}

func TestSpendOverride_PublishesLimitsAndQueueEvents(t *testing.T) {
	t.Parallel()
	r := startGateRig(t, func(c *server.Config) { c.LimitsEventInterval = 50 * time.Millisecond })
	events := rigs.EventStream(t, r.Harness)
	r.say(t, noReport, reachedReset)
	r.refresh(t)
	deadline := time.After(10 * time.Second)
	// The refresh's own limits event comes first; the override's is the next one.
	for got := false; !got; {
		select {
		case ev := <-events:
			got = ev.Type == wire.EventLimitsChanged
		case <-deadline:
			t.Fatal("no limits event after the refresh")
		}
	}
	r.override(t, "claude")
	want := map[string]bool{wire.EventLimitsChanged: false, wire.EventQueueChanged: false}
	for missing := len(want); missing > 0; {
		select {
		case ev := <-events:
			if seen, ok := want[ev.Type]; ok && !seen {
				want[ev.Type] = true
				missing--
			}
		case <-deadline:
			t.Fatalf("events seen = %v", want)
		}
	}
}

func TestStoreOverride(t *testing.T) {
	tests := []struct {
		name     string
		after    []*spendlimit.Limit
		wantHold bool
		wantMark bool
	}{
		{"kept on the same reading", []*spendlimit.Limit{lim(250, 250, reset1)}, false, true},
		{"kept when used rises", []*spendlimit.Limit{lim(260, 250, reset1)}, false, true},
		{"kept with no reset time", []*spendlimit.Limit{lim(250, 250, time.Time{})}, false, true},
		{"new amount drops it for good", []*spendlimit.Limit{lim(250, 300, reset1), lim(250, 250, reset1)}, true, false},
		{"new reset drops it", []*spendlimit.Limit{lim(250, 250, reset2)}, true, false},
		{"removed limit drops it for good", []*spendlimit.Limit{nil, lim(250, 250, reset1)}, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			s := spendlimit.OpenStore(dir)
			apply(t, s, lim(250, 250, reset1))
			if lifted, until, err := s.Lift(t0); err != nil || !lifted || !until.Equal(reset1) {
				t.Fatalf("lift = %v, %v, %v", lifted, until, err)
			}
			if _, on := s.HoldOn(t0); on {
				t.Fatal("hold on right after the lift")
			}
			if lifted, _, _ := s.Lift(t0); lifted {
				t.Fatal("a second lift lifted")
			}
			s = spendlimit.OpenStore(dir)
			for _, l := range tc.after {
				apply(t, s, l)
			}
			_, on := s.HoldOn(t0)
			if on != tc.wantHold {
				t.Errorf("hold on = %v, want %v", on, tc.wantHold)
			}
			if b := s.Block(t0, 0); (b != nil && b.Overridden) != tc.wantMark {
				t.Errorf("block = %+v, want overridden %v", b, tc.wantMark)
			}
		})
	}
	t.Run("nothing to lift", func(t *testing.T) {
		s := spendlimit.OpenStore(t.TempDir())
		apply(t, s, lim(100, 250, reset1))
		if lifted, _, _ := s.Lift(t0); lifted {
			t.Error("lifted below the limit")
		}
	})
}
