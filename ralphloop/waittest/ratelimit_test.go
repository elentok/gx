package waittest

import (
	"cmp"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/testutil/runnerfake"
)

// promptHookRunner runs onPrompt after each delivered prompt, with the count so far.
type promptHookRunner struct {
	*runnerfake.Runner
	onPrompt func(n int)
	n        int
}

func (r *promptHookRunner) Prompt(s agentrunner.Session, text string) error {
	err := r.Runner.Prompt(s, text)
	if err == nil {
		r.n++
		r.onPrompt(r.n)
	}
	return err
}

var rateLimitClock = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// rateLimitFixture is an idle, rate-limited agent with a finished report (so the
// stall nudge cannot fire) on a fake clock that Sleep advances.
func rateLimitFixture(t *testing.T, limit func(r *runnerfake.Runner), onPrompt func(r *runnerfake.Runner, n int)) (deps.Deps, *runnerfake.Runner, ralphloop.OneIteration, *[]time.Duration, *[]bool) {
	t.Helper()
	d, r, one, sleeps := stallNudgeFixture(t, "finished", 2*time.Minute)
	*sleeps = nil
	now := rateLimitClock
	d.Now = func() time.Time { return now }
	d.Sleep = func(dur time.Duration) {
		*sleeps = append(*sleeps, dur)
		now = now.Add(dur)
	}
	d.Runner = &promptHookRunner{Runner: r, onPrompt: func(n int) { onPrompt(r, n) }}
	limit(r)
	var holds []bool
	one.OnRateLimit = func(limited bool, _ time.Time) { holds = append(holds, limited) }
	return d, r, one, sleeps, &holds
}

func eventsOfType(t *testing.T, one ralphloop.OneIteration, typ events.Type) int {
	t.Helper()
	evs, _, err := runlog.ReadEvents(one.ScratchDir, one.Epic)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, ev := range evs {
		if ev.Type == string(typ) {
			n++
		}
	}
	return n
}

// holdSleeps returns the first n sleeps; the finish path sleeps after the hold.
func holdSleeps(sleeps []time.Duration, n int) []time.Duration {
	if len(sleeps) < n {
		return sleeps
	}
	return sleeps[:n]
}

func clearOn(n int) func(r *runnerfake.Runner, got int) {
	return func(r *runnerfake.Runner, got int) {
		if got >= n {
			r.SetRateLimit("iter-01", time.Time{})
		}
	}
}

func TestWaitIterationFinished_RateLimitHoldsUntilResetPlusBuffer(t *testing.T) {
	d, r, one, sleeps, holds := rateLimitFixture(t, func(r *runnerfake.Runner) {
		r.SetRateLimit("iter-01", rateLimitClock.Add(30*time.Second))
	}, clearOn(1))
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue"}) {
		t.Errorf("prompts = %q, want one continue and no stall nudge", got)
	}
	if want := 30*time.Second + supervise.RateLimitResetBuffer; fakes.Slept(holdSleeps(*sleeps, 6)) != want {
		t.Errorf("sleeps = %v, want %v first", *sleeps, want)
	}
	if !slices.Equal(*holds, []bool{true, false}) {
		t.Errorf("OnRateLimit calls = %v, want hold then release", *holds)
	}
	if n := eventsOfType(t, one, events.PausedRateLimit); n != 1 {
		t.Errorf("paused-rate-limit events = %d, want 1", n)
	}
	if n := eventsOfType(t, one, events.Resumed); n != 1 {
		t.Errorf("resumed events = %d, want 1", n)
	}
}

// A limit that lands during the stall delay holds the idle, unreported merge
// agent: no stall nudge is typed before the hold, and it is not left to pause.
func TestWaitIterationFinished_RateLimitedIdleAgentIsNotNudged(t *testing.T) {
	d, r, one, sleeps := stallNudgeFixture(t, "", 2*time.Minute)
	one.Ticket.Type = "merge"
	now := rateLimitClock
	d.Now = func() time.Time { return now }
	d.Sleep = func(dur time.Duration) {
		*sleeps = append(*sleeps, dur)
		now = now.Add(dur)
		if dur == one.StallNudgeDelay {
			r.SetRateLimit("iter-01", now.Add(30*time.Second))
		}
	}
	d.Runner = &promptHookRunner{Runner: r, onPrompt: func(n int) {
		r.SetRateLimit("iter-01", time.Time{})
		front := "---\nid: \"01\"\nstatus: claimed\ntype: implement\niteration_status: finished\n---\n# A\n"
		if err := os.WriteFile(one.Ticket.Path, []byte(front), 0o644); err != nil {
			t.Error(err)
		}
	}}
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue"}) {
		t.Errorf("prompts = %q, want one continue and no stall nudge", got)
	}
	if n := eventsOfType(t, one, events.StallNudged); n != 0 {
		t.Errorf("stall-nudged events = %d, want 0", n)
	}
	if n := eventsOfType(t, one, events.PausedRateLimit); n != 1 {
		t.Errorf("paused-rate-limit events = %d, want 1", n)
	}
}

func TestWaitIterationFinished_RateLimitPastResetContinuesAtOnce(t *testing.T) {
	d, r, one, sleeps, _ := rateLimitFixture(t, func(r *runnerfake.Runner) {
		r.SetRateLimit("iter-01", rateLimitClock.Add(-time.Hour))
	}, clearOn(1))
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue"}) {
		t.Errorf("prompts = %q, want one continue", got)
	}
	if slices.Contains(*sleeps, supervise.RateLimitResetBuffer) || slices.Contains(*sleeps, supervise.RateLimitPollInterval) {
		t.Errorf("sleeps = %v, want no hold sleep", *sleeps)
	}
}

func TestWaitIterationFinished_RateLimitReleaseFileEndsTheHoldBeforeTheReset(t *testing.T) {
	release := filepath.Join(t.TempDir(), "release")
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(supervise.RateLimitReleaseFileEnv, release)
	d, r, one, sleeps, _ := rateLimitFixture(t, func(r *runnerfake.Runner) {
		r.SetRateLimit("iter-01", rateLimitClock.Add(time.Hour))
	}, clearOn(1))
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue"}) {
		t.Errorf("prompts = %q, want one continue", got)
	}
	if fakes.Slept(*sleeps) >= time.Hour {
		t.Errorf("sleeps = %v, want the release file to end the hold early", *sleeps)
	}
}

func TestWaitIterationFinished_RateLimitUnknownResetPollsWhileLimitedAgain(t *testing.T) {
	d, r, one, sleeps, _ := rateLimitFixture(t, func(r *runnerfake.Runner) {
		r.SetLimitedUnknownReset("iter-01")
	}, clearOn(2))
	waitStallFixture(t, d, one)
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue", "continue"}) {
		t.Errorf("prompts = %q, want two continues", got)
	}
	if want := 2 * supervise.RateLimitPollInterval; fakes.Slept(holdSleeps(*sleeps, 40)) != want {
		t.Errorf("sleeps = %v, want %v first", *sleeps, want)
	}
}

// codexBlockedLimitFixture is a blocked Codex agent on pty with a quota limit
// that resets in a minute; onReset runs once the hold has slept past buffer.
func codexBlockedLimitFixture(t *testing.T, buffer time.Duration, onReset func(r *runnerfake.Runner)) (deps.Deps, *runnerfake.Runner, ralphloop.OneIteration, *[]time.Duration) {
	t.Helper()
	d, r, one, sleeps, _ := rateLimitFixture(t, func(r *runnerfake.Runner) {
		r.SetState("iter-01", agentrunner.StateBlocked, "Approve command?")
		r.SetRateLimit("iter-01", rateLimitClock.Add(time.Minute))
	}, func(*runnerfake.Runner, int) {})
	one.Agent, one.Runner = agent.AgentCodex, agentrunner.ChoicePTY
	d.RateLimitResetBuffer = buffer
	fakes.OnSlept(&d, time.Minute+cmp.Or(buffer, supervise.RateLimitResetBuffer), func() {
		r.SetRateLimit("iter-01", time.Time{})
		if onReset != nil {
			onReset(r)
		}
	})
	return d, r, one, sleeps
}

func TestWaitIterationFinished_RateLimitResetBufferOverridesTheDefault(t *testing.T) {
	d, _, one, sleeps := codexBlockedLimitFixture(t, time.Second, func(r *runnerfake.Runner) {
		r.SetState("iter-01", agentrunner.StateIdle, "")
	})
	if err := waitBlocked(t, d, one); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if want := time.Minute + time.Second; fakes.Slept(holdSleeps(*sleeps, 5)) != want {
		t.Errorf("sleeps = %v, want %v first", *sleeps, want)
	}
}

func TestWaitIterationFinished_CodexQuotaWhileBlockedHoldsThenContinues(t *testing.T) {
	d, r, one, sleeps := codexBlockedLimitFixture(t, 0, func(r *runnerfake.Runner) {
		r.SetState("iter-01", agentrunner.StateIdle, "")
	})
	if err := waitBlocked(t, d, one); err != nil {
		t.Fatalf("err = %v, want nil: a Codex quota holds, it does not pause", err)
	}
	if fakes.Slept(holdSleeps(*sleeps, 8)) != time.Minute+supervise.RateLimitResetBuffer {
		t.Errorf("sleeps = %v, want the hold sleep first", *sleeps)
	}
	if got := r.Prompts("iter-01"); !slices.Equal(got, []string{"continue"}) {
		t.Errorf("prompts = %q, want one continue", got)
	}
}

func TestWaitIterationFinished_CodexBlockedAfterQuotaResetPausesWithoutContinue(t *testing.T) {
	d, r, one, sleeps := codexBlockedLimitFixture(t, 0, nil)
	var paused *supervise.BlockedPausedError
	if err := waitBlocked(t, d, one); !errors.As(err, &paused) {
		t.Fatalf("err = %v, want *supervise.BlockedPausedError", err)
	}
	if want, dwell := time.Minute+supervise.RateLimitResetBuffer, supervise.BlockedDwellMs*time.Millisecond; fakes.Slept(*sleeps) != want+dwell || (*sleeps)[len(*sleeps)-1] != dwell {
		t.Errorf("sleeps = %v, want hold then dwell", *sleeps)
	}
	if got := r.Prompts("iter-01"); len(got) != 0 {
		t.Errorf("prompts = %q, want no continue", got)
	}
}

func TestWaitIterationFinished_RateLimitedBlockedAgentHolds(t *testing.T) {
	d, r, one, sleeps, _ := rateLimitFixture(t, func(r *runnerfake.Runner) {
		r.SetState("iter-01", agentrunner.StateBlocked, "usage limit")
		r.SetRateLimit("iter-01", rateLimitClock.Add(time.Minute))
	}, func(*runnerfake.Runner, int) {})
	one.Agent, one.Runner = agent.AgentClaude, agentrunner.ChoiceHeadless
	fakes.OnSlept(&d, time.Minute+supervise.RateLimitResetBuffer, func() {
		r.SetState("iter-01", agentrunner.StateIdle, "")
		r.SetRateLimit("iter-01", time.Time{})
	})
	err := waitBlocked(t, d, one)
	var paused *supervise.BlockedPausedError
	if errors.As(err, &paused) || err != nil {
		t.Fatalf("err = %v, want nil: a limited block holds, it does not pause", err)
	}
	if fakes.Slept(holdSleeps(*sleeps, 8)) != time.Minute+supervise.RateLimitResetBuffer {
		t.Errorf("sleeps = %v, want the hold sleep first", *sleeps)
	}
}
