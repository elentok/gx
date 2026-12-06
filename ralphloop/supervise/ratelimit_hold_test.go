package supervise

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/testutil/runnerfake"
)

// clearLimitRunner stops reporting the limit after clearAfter prompts.
type clearLimitRunner struct {
	*runnerfake.Runner
	clearAfter, prompts int
}

func (r *clearLimitRunner) Prompt(s agentrunner.Session, text string) error {
	if r.prompts++; r.prompts == r.clearAfter {
		r.SetRateLimit(s.Label, time.Time{})
	}
	return r.Runner.Prompt(s, text)
}

// refuseFirstPromptRunner refuses the first prompt as not ready.
type refuseFirstPromptRunner struct {
	*clearLimitRunner
	refused bool
}

func (r *refuseFirstPromptRunner) Prompt(s agentrunner.Session, text string) error {
	if !r.refused {
		r.refused = true
		return fmt.Errorf("not at the prompt: %w", agentrunner.ErrNotReady)
	}
	return r.clearLimitRunner.Prompt(s, text)
}

var holdClock = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// holdFixture is an idle agent on a fake clock that Sleep advances. A test sets
// onSleep and onPrompt to change the agent; both get the total slept so far.
type holdFixture struct {
	*runnerfake.Runner
	d                 deps.Deps
	p                 LaunchParams
	slept             time.Duration
	onSleep, onPrompt func(slept time.Duration)
	promptedAt        []time.Duration
	holds             []bool
	continuedAfter    []time.Duration
	// onWait runs at each turn-end wait; an error it returns is the wait's result.
	onWait func() error
}

func newHoldFixture(t *testing.T) *holdFixture {
	t.Helper()
	fake := runnerfake.NewRunner()
	fake.PromptState = agentrunner.StateIdle
	s, err := fake.Start(agentrunner.StartOptions{Label: "iter-01"})
	if err != nil {
		t.Fatal(err)
	}
	f := &holdFixture{Runner: fake, p: LaunchParams{Label: s.Label, Session: s, ScratchDir: t.TempDir(), EpicName: "e"}}
	f.d = deps.Deps{
		Runner: f,
		Now:    func() time.Time { return holdClock.Add(f.slept) },
		Sleep: func(dur time.Duration) {
			f.slept += dur
			if f.onSleep != nil {
				f.onSleep(f.slept)
			}
		},
	}
	return f
}

func (f *holdFixture) Prompt(s agentrunner.Session, text string) error {
	f.promptedAt = append(f.promptedAt, f.slept)
	err := f.Runner.Prompt(s, text)
	if f.onPrompt != nil {
		f.onPrompt(f.slept)
	}
	return err
}

// Wait ends a working turn as soon as the loop waits for it.
func (f *holdFixture) Wait(s agentrunner.Session, states []agentrunner.State, timeout time.Duration) (agentrunner.Status, error) {
	if f.onWait != nil {
		if err := f.onWait(); err != nil {
			return agentrunner.Status{}, err
		}
	}
	f.SetState(s.Label, agentrunner.StateIdle, "")
	return f.Runner.Wait(s, states, timeout)
}

func (f *holdFixture) limit(resetAt time.Time) { f.SetRateLimit(f.p.Label, resetAt) }

func (f *holdFixture) release() { f.limit(time.Time{}) }

func (f *holdFixture) hold(t *testing.T, resetAt time.Time) {
	t.Helper()
	onRateLimit := func(limited bool, _ time.Time) { f.holds = append(f.holds, limited) }
	onContinued := func() { f.continuedAfter = append(f.continuedAfter, f.slept) }
	if err := HoldRateLimit(f.d, onRateLimit, onContinued, f.p, RunnerFinishStates, resetAt); err != nil {
		t.Fatal(err)
	}
}

func TestHoldRateLimit_SamePastResetSleepsBetweenPrompts(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(-time.Hour)
	f.limit(reset)
	f.d.Runner = &clearLimitRunner{Runner: f.Runner, clearAfter: 3}

	f.hold(t, reset)

	if got := f.Prompts(f.p.Label); !slices.Equal(got, []string{"continue", "continue", "continue"}) {
		t.Errorf("prompts = %q, want three continues", got)
	}
	// None before the first prompt: a past reset continues at once.
	if want := 2 * RateLimitPollInterval; f.slept != want {
		t.Errorf("slept %v, want %v", f.slept, want)
	}
}

func TestHoldRateLimit_ResumedCarriesTheSummedSleepsOnly(t *testing.T) {
	cases := map[string]struct {
		reset time.Time
		want  int
	}{
		"past reset continues at once": {holdClock.Add(-time.Hour), 2 * int(RateLimitPollInterval/time.Second)},
		"known reset":                  {holdClock.Add(10 * time.Minute), 10*60 + int(RateLimitResetBuffer/time.Second)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			if err := os.MkdirAll(filepath.Dir(runlog.RunLogPath(f.p.ScratchDir, f.p.EpicName)), 0o755); err != nil {
				t.Fatal(err)
			}
			f.limit(tc.reset)
			if tc.reset.Before(holdClock) {
				f.d.Runner = &clearLimitRunner{Runner: f.Runner, clearAfter: 3}
			} else {
				f.d.Runner = &clearLimitRunner{Runner: f.Runner, clearAfter: 1}
			}
			// The turn after "continue" is work, not wait.
			f.onPrompt = func(time.Duration) { f.slept += time.Hour }
			f.hold(t, tc.reset)

			evs, _, err := runlog.ReadEvents(f.p.ScratchDir, f.p.EpicName)
			if err != nil {
				t.Fatal(err)
			}
			evs = slices.DeleteFunc(evs, func(ev runlog.Event) bool { return ev.Type != string(events.Resumed) })
			if len(evs) != 1 || evs[0].WaitedSeconds != tc.want {
				t.Errorf("resumed events = %+v, want one with waited_seconds %d", evs, tc.want)
			}
		})
	}
}

func TestHoldRateLimit_LogsARefusedContinue(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(-time.Hour)
	f.limit(reset)
	// AppendEvent drops events for an epic with no directory.
	if err := os.MkdirAll(filepath.Dir(runlog.RunLogPath(f.p.ScratchDir, f.p.EpicName)), 0o755); err != nil {
		t.Fatal(err)
	}
	f.d.Runner = &refuseFirstPromptRunner{clearLimitRunner: &clearLimitRunner{Runner: f.Runner, clearAfter: 1}}

	f.hold(t, reset)

	evs, _, err := runlog.ReadEvents(f.p.ScratchDir, f.p.EpicName)
	if err != nil {
		t.Fatal(err)
	}
	refused := slices.DeleteFunc(evs, func(ev runlog.Event) bool { return ev.Type != string(events.RateLimitPromptRefused) })
	if len(refused) != 1 || !strings.Contains(refused[0].Reason, agentrunner.ErrNotReady.Error()) {
		t.Errorf("rate-limit-prompt-refused events = %+v, want one with the runner's error", refused)
	}
}

func TestHoldRateLimit_SignalsEveryContinue(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(-time.Hour)
	f.limit(reset)
	f.d.Runner = &clearLimitRunner{Runner: f.Runner, clearAfter: 3}

	f.hold(t, reset)

	want := []time.Duration{0, RateLimitPollInterval, 2 * RateLimitPollInterval}
	if !slices.Equal(f.continuedAfter, want) {
		t.Errorf("continue signalled after %v, want %v", f.continuedAfter, want)
	}
}

func TestHoldRateLimit_ReleasedLimitEndsTheHoldEarly(t *testing.T) {
	cases := map[string]func(f *holdFixture) time.Time{
		"known reset": func(f *holdFixture) time.Time {
			f.limit(holdClock.Add(time.Hour))
			return holdClock.Add(time.Hour)
		},
		"unknown reset": func(f *holdFixture) time.Time {
			f.SetLimitedUnknownReset(f.p.Label)
			return time.Time{}
		},
	}
	for name, limit := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			resetAt := limit(f)
			f.onSleep = func(time.Duration) { f.release() }

			f.hold(t, resetAt)

			if want := []time.Duration{RateLimitRecheckInterval}; !slices.Equal(f.promptedAt, want) {
				t.Errorf("continue sent after %v, want %v", f.promptedAt, want)
			}
		})
	}
}

func TestHoldRateLimit_ReleasedWorkingAgentGetsNoPrompt(t *testing.T) {
	f := newHoldFixture(t)
	f.limit(holdClock.Add(time.Hour))
	f.onSleep = func(time.Duration) {
		f.SetState(f.p.Label, agentrunner.StateWorking, "")
		f.release()
	}

	f.hold(t, holdClock.Add(time.Hour))

	if got := f.Prompts(f.p.Label); len(got) != 0 {
		t.Errorf("prompts = %q, want none for a working agent", got)
	}
	// The hold stopped waiting, though it typed nothing.
	if len(f.continuedAfter) != 1 {
		t.Errorf("continue signalled after %v, want once", f.continuedAfter)
	}
	if !slices.Equal(f.holds, []bool{true, false}) {
		t.Errorf("OnRateLimit calls = %v, want hold then release", f.holds)
	}
}

// Neither a failed read nor a busy agent says the limit is gone.
func TestHoldRateLimit_OutlastsNonReleases(t *testing.T) {
	cases := map[string]func(f *holdFixture){
		"read error": func(f *holdFixture) { f.SetRateLimitErr(f.p.Label, errors.New("no transcript")) },
		"busy agent": func(f *holdFixture) { f.SetState(f.p.Label, agentrunner.StateWorking, "") },
	}
	reset := holdClock.Add(time.Minute)
	full := time.Minute + RateLimitResetBuffer
	for name, during := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			f.limit(reset)
			f.onSleep = func(slept time.Duration) {
				if slept < full {
					during(f)
					return
				}
				f.SetRateLimitErr(f.p.Label, nil)
				f.release()
			}

			f.hold(t, reset)

			if want := []time.Duration{full}; !slices.Equal(f.promptedAt, want) {
				t.Errorf("continue sent after %v, want %v", f.promptedAt, want)
			}
			if !slices.Equal(f.holds, []bool{true, false}) {
				t.Errorf("OnRateLimit calls = %v, want one hold that was not cut short", f.holds)
			}
		})
	}
}

// A reset the hold was released from is still ahead, so it is waited for again.
func TestHoldRateLimit_SameResetAfterEarlyReleaseIsWaitedFor(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(time.Hour)
	f.limit(reset)
	f.onSleep = func(slept time.Duration) {
		if slept == RateLimitRecheckInterval {
			f.release()
		}
	}
	f.onPrompt = func(time.Duration) {
		if len(f.promptedAt) == 1 {
			f.limit(reset)
			return
		}
		f.release()
	}

	f.hold(t, reset)

	want := []time.Duration{RateLimitRecheckInterval, time.Hour + RateLimitResetBuffer}
	if !slices.Equal(f.promptedAt, want) {
		t.Errorf("continues sent after %v, want %v", f.promptedAt, want)
	}
}

// serverRelease gives the hold a release hook that reports each pending release once.
func (f *holdFixture) serverRelease(pending *int) {
	f.d.TakeRateLimitRelease = func() bool {
		if *pending == 0 {
			return false
		}
		*pending--
		return true
	}
}

func TestHoldRateLimit_ServerReleaseContinuesAtOnce(t *testing.T) {
	cases := map[string]time.Time{
		"known reset":   holdClock.Add(time.Hour),
		"unknown reset": {},
	}
	for name, reset := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			f.limit(reset)
			pending := 1
			f.serverRelease(&pending)
			f.onPrompt = func(time.Duration) { f.release() }

			f.hold(t, reset)

			if len(f.promptedAt) != 1 || f.promptedAt[0] > rateLimitServerPoll {
				t.Errorf("continue sent after %v, want one within %v", f.promptedAt, rateLimitServerPoll)
			}
		})
	}
}

// A working agent and a Codex agent on its dialog need no prompt, and the run
// stops counting as limited before the turn ends.
func TestHoldRateLimit_ServerReleaseSendsNoPromptWhenNotWaiting(t *testing.T) {
	cases := map[string]struct {
		agent agent.AgentKind
		state agentrunner.State
	}{
		"working agent": {agent.AgentClaude, agentrunner.StateWorking},
		"codex dialog":  {agent.AgentCodex, agentrunner.StateBlocked},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			f.p.Agent = tc.agent
			reset := holdClock.Add(time.Hour)
			f.limit(reset)
			f.SetState(f.p.Label, tc.state, "")
			pending := 1
			f.serverRelease(&pending)
			var holdsAtTurnEnd []bool
			f.onWait = func() error {
				holdsAtTurnEnd = slices.Clone(f.holds)
				f.release()
				return nil
			}

			f.hold(t, reset)

			if got := f.Prompts(f.p.Label); len(got) != 0 {
				t.Errorf("prompts = %q, want none", got)
			}
			if !slices.Equal(holdsAtTurnEnd, []bool{true, false}) {
				t.Errorf("OnRateLimit calls at the turn end = %v, want hold then release", holdsAtTurnEnd)
			}
		})
	}
}

// An agent refused again is held again, and a second release continues it again.
func TestHoldRateLimit_ServerReleaseOfARefusedAgentHoldsAgain(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(time.Hour)
	f.limit(reset)
	pending := 1
	f.serverRelease(&pending)
	f.onSleep = func(time.Duration) {
		if len(f.promptedAt) == 1 && pending == 0 {
			pending = 1
		}
	}
	f.onPrompt = func(time.Duration) {
		if len(f.promptedAt) == 1 {
			f.limit(reset)
			return
		}
		f.release()
	}

	f.hold(t, reset)

	if len(f.promptedAt) != 2 || f.promptedAt[1] > 2*rateLimitServerPoll {
		t.Errorf("continues sent after %v, want two, the second within a poll of the second release", f.promptedAt)
	}
	marks := 0
	for _, limited := range f.holds {
		if limited {
			marks++
		}
	}
	if marks != 2 || f.holds[len(f.holds)-1] {
		t.Errorf("OnRateLimit calls = %v, want two holds and a final release", f.holds)
	}
}

// A release that lands while the hold waits for the turn after the timer's
// continue clears the mark before the turn ends and sends nothing more.
func TestHoldRateLimit_ServerReleaseDuringTurnWaitClearsTheMark(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(time.Minute)
	f.limit(reset)
	pending, waits := 0, 0
	f.serverRelease(&pending)
	var holdsAtTurnEnd []bool
	f.onWait = func() error {
		if waits++; waits == 1 {
			pending = 1
			return agentrunner.ErrTimeout
		}
		holdsAtTurnEnd = slices.Clone(f.holds)
		f.release()
		return nil
	}

	f.hold(t, reset)

	if got := f.Prompts(f.p.Label); !slices.Equal(got, []string{"continue"}) {
		t.Errorf("prompts = %q, want only the timer's continue", got)
	}
	if !slices.Equal(holdsAtTurnEnd, []bool{true, false}) {
		t.Errorf("OnRateLimit calls at the turn end = %v, want hold then release", holdsAtTurnEnd)
	}
}

// A turn wait that times out while the agent works and reads as not limited
// clears the mark before the turn ends; a limit still reported, or a failed
// read, keeps it.
func TestHoldRateLimit_TimedOutWaitClearsTheMarkOnlyForARecoveredAgent(t *testing.T) {
	boom := errors.New("read failed")
	cases := map[string]struct {
		afterTimeout func(f *holdFixture)
		want         []bool
	}{
		"working and not limited": {afterTimeout: func(f *holdFixture) { f.release() }, want: []bool{true, false}},
		"still limited":           {afterTimeout: func(*holdFixture) {}, want: []bool{true}},
		"failed read": {
			afterTimeout: func(f *holdFixture) { f.release(); f.SetRateLimitErr(f.p.Label, boom) },
			want:         []bool{true},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHoldFixture(t)
			reset := holdClock.Add(time.Minute)
			f.limit(reset)
			waits := 0
			var holdsAtTurnEnd []bool
			f.onWait = func() error {
				if waits++; waits == 1 {
					f.SetState(f.p.Label, agentrunner.StateWorking, "")
					tc.afterTimeout(f)
					return agentrunner.ErrTimeout
				}
				holdsAtTurnEnd = slices.Clone(f.holds)
				f.SetRateLimitErr(f.p.Label, nil)
				f.release()
				return nil
			}

			f.hold(t, reset)

			if !slices.Equal(holdsAtTurnEnd, tc.want) {
				t.Errorf("OnRateLimit calls at the turn end = %v, want %v", holdsAtTurnEnd, tc.want)
			}
		})
	}
}

// A turn that cleared the mark and then ends limited sets it again.
func TestHoldRateLimit_TurnEndingLimitedAfterTheMarkClearedSetsItAgain(t *testing.T) {
	f := newHoldFixture(t)
	reset := holdClock.Add(time.Minute)
	f.limit(reset)
	waits := 0
	f.onWait = func() error {
		switch waits++; waits {
		case 1:
			f.SetState(f.p.Label, agentrunner.StateWorking, "")
			f.release()
			return agentrunner.ErrTimeout
		case 2:
			f.limit(reset.Add(time.Hour))
		default:
			f.release()
		}
		return nil
	}

	f.hold(t, reset)

	if want := []bool{true, false, true, false}; !slices.Equal(f.holds, want) {
		t.Errorf("OnRateLimit calls = %v, want %v", f.holds, want)
	}
}

// The release file ends a sleep for a known reset only: with none, ending it
// would send "continue" over and over.
func TestHoldRateLimit_ReleaseFileDoesNotEndAnUnknownResetSleep(t *testing.T) {
	cases := map[string]struct {
		limit func(f *holdFixture) time.Time
		want  []time.Duration
	}{
		"unknown reset": {
			limit: func(f *holdFixture) time.Time {
				f.SetLimitedUnknownReset(f.p.Label)
				return time.Time{}
			},
			want: []time.Duration{RateLimitPollInterval, 2 * RateLimitPollInterval},
		},
		"same known reset reported again": {
			limit: func(f *holdFixture) time.Time {
				f.limit(holdClock.Add(time.Hour))
				return holdClock.Add(time.Hour)
			},
			want: []time.Duration{0, RateLimitPollInterval},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "release")
			if err := os.WriteFile(file, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv(RateLimitReleaseFileEnv, file)
			f := newHoldFixture(t)
			resetAt := tc.limit(f)
			f.onPrompt = func(time.Duration) {
				if len(f.promptedAt) == 2 {
					f.release()
				}
			}

			f.hold(t, resetAt)

			if !slices.Equal(f.promptedAt, tc.want) {
				t.Errorf("continues sent after %v, want %v", f.promptedAt, tc.want)
			}
		})
	}
}

// claude can open its usage limit menu during the dwell.
func TestDwellThenPauseBlocked_LimitShownDuringTheDwellDoesNotPause(t *testing.T) {
	f := newHoldFixture(t)
	f.SetState(f.p.Label, agentrunner.StateBlocked, "usage limit")
	f.onSleep = func(time.Duration) { f.limit(holdClock.Add(time.Hour)) }

	reason, paused, err := DwellThenPauseBlocked(f.d, f.p, agentrunner.ChoicePTY, "")

	if err != nil || paused {
		t.Fatalf("DwellThenPauseBlocked = %q, %v, %v; want no pause", reason, paused, err)
	}
}
