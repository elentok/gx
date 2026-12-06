package supervise

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/runlog"
)

// RateLimitPollInterval is how often HoldRateLimit re-checks a pane when the
// reset time in its rate-limit message couldn't be parsed.
const RateLimitPollInterval = 5 * time.Minute

// RateLimitRecheckInterval is how often a sleeping hold asks whether the limit
// is gone.
const RateLimitRecheckInterval = 15 * time.Second

// RateLimitResetBuffer is added past a successfully-parsed reset time so the
// loop wakes just after the quota actually rolls over, not right at it.
const RateLimitResetBuffer = 60 * time.Second

// RateLimitReleaseFileEnv names a file whose existence ends a rate-limit hold's
// sleep early, for a known reset only. Only the e2e fixture sets it, so a flow
// can keep the window open as long as it needs instead of racing a real-time
// reset.
const RateLimitReleaseFileEnv = "GX_RATE_LIMIT_RELEASE_FILE"

const rateLimitReleasePoll = 100 * time.Millisecond

// rateLimitServerPoll is how often a hold asks the server whether it was released.
const rateLimitServerPoll = time.Second

// sleepRateLimit waits out a hold. It ends early once the runner no longer
// reports a limit, which released says, or, for a known reset, once the release
// file exists: with an unknown reset that file would leave no pause between
// prompts. It takes no new reset time from the rechecks: a clock time resolved
// after it passed means the next day. wait is counted down rather than read from
// the clock.
//
// releasedByServer is a release through d.TakeRateLimitRelease; it works for an
// unknown reset too, and the caller treats it like an early release. Every sleep
// is added to *slept, measured on the wall clock so time the computer was
// asleep counts.
func sleepRateLimit(d deps.Deps, p LaunchParams, wait time.Duration, knownReset bool, slept *time.Duration) sleepResult {
	var file string
	if knownReset {
		file = os.Getenv(RateLimitReleaseFileEnv)
	}
	step := RateLimitRecheckInterval
	if file != "" {
		step = rateLimitReleasePoll
	}
	if d.TakeRateLimitRelease != nil {
		step = min(step, rateLimitServerPoll)
	}
	var sinceCheck time.Duration
	for wait > 0 {
		if serverReleased(d) {
			return releasedByServer
		}
		if file != "" {
			if _, err := os.Stat(file); err == nil {
				return waited
			}
		}
		next := min(wait, step)
		start := d.Now().Round(0)
		d.Sleep(next)
		*slept += d.Now().Round(0).Sub(start)
		wait -= next
		sinceCheck += next
		if wait > 0 && sinceCheck >= RateLimitRecheckInterval {
			sinceCheck = 0
			// A failed read also answers "not limited", so it releases nothing.
			if _, limited, _, err := RunnerRateLimit(d, p); err == nil && !limited {
				return releasedByRunner
			}
		}
	}
	return waited
}

// sleepResult says how a hold's sleep ended. The release file ends it as waited:
// the reset it stands for is still counted as waited for.
type sleepResult int

const (
	waited sleepResult = iota
	releasedByRunner
	releasedByServer
)

// serverReleased polls the server's release of the hold.
func serverReleased(d deps.Deps) bool {
	return d.TakeRateLimitRelease != nil && d.TakeRateLimitRelease()
}

func working(d deps.Deps, p LaunchParams) bool {
	st, err := d.Runner.Status(p.SessionOrDefault())
	return err == nil && st.State == agentrunner.StateWorking
}

func codexBlocked(d deps.Deps, p LaunchParams) bool {
	st, err := d.Runner.Status(p.SessionOrDefault())
	return err == nil && st.State == agentrunner.StateBlocked
}

// HoldRateLimit keeps a rate-limited agent in place: no nudge, no pause kind,
// no question ticket. It sends "continue" once the reset (plus RateLimitResetBuffer)
// has passed, or every RateLimitPollInterval when the reset is unknown, or as
// soon as the runner stops reporting the limit, and returns when a turn ends
// without the runner reporting a limit. It asks the runner after each turn, not
// the transcript alone: on PTY an idle agent's transcript keeps the old error as
// its newest entry. onContinued hears each time the hold stops waiting to send
// "continue", also when it sends none.
func HoldRateLimit(d deps.Deps, onRateLimit func(limited bool, resetAt time.Time), onContinued func(), p LaunchParams, waitStates []agentrunner.State, resetAt time.Time) error {
	sessionID := ""
	if status, err := d.Runner.Status(p.SessionOrDefault()); err == nil {
		sessionID = status.SessionID
	}
	reason := "rate limit detected"
	if !resetAt.IsZero() {
		reason = fmt.Sprintf("rate limit detected, resets %s", resetAt.UTC().Format(time.RFC3339))
	}
	p.EventSink().IterationPaused(p.Ticket, p.Label, runlog.PauseRateLimit, reason)
	if err := p.LogAgentEvent(string(events.PausedRateLimit), sessionID, reason); err != nil {
		return err
	}
	clearLimit := func() {
		if onRateLimit != nil {
			onRateLimit(false, time.Time{})
		}
	}
	var waitedFor time.Time
	var slept time.Duration
	for {
		if onRateLimit != nil {
			onRateLimit(true, resetAt)
		}
		wait := RateLimitPollInterval
		if !resetAt.IsZero() {
			wait = resetAt.Add(cmp.Or(d.RateLimitResetBuffer, RateLimitResetBuffer)).Sub(d.Now())
		}
		result := sleepRateLimit(d, p, wait, !resetAt.IsZero(), &slept)
		released := result != waited
		// A reset the sleep was released from is still ahead, not waited for.
		if !released && !resetAt.IsZero() {
			waitedFor = resetAt
		}
		// The run stops counting as limited at once, with or without a prompt.
		if result == releasedByServer {
			clearLimit()
		}
		// A Codex pane back on its own dialog is not waiting for "continue": that
		// is a prompt, not a dialog answer. Release the hold and let the caller's
		// blocked rule pause it. An agent that went back to work on an early
		// release needs no prompt either.
		if !(released && working(d, p)) && !(p.Agent == agent.AgentCodex && codexBlocked(d, p)) {
			// A refused prompt means the agent is already working (claude's own
			// auto-continue) or blocked; the wait below and the caller handle both.
			if err := d.Runner.Prompt(p.SessionOrDefault(), "continue"); errors.Is(err, agentrunner.ErrNotReady) {
				// Harmless when the agent went on alone, so only logged.
				if logErr := p.LogAgentEvent(string(events.RateLimitPromptRefused), sessionID, err.Error()); logErr != nil {
					return logErr
				}
			} else if err != nil {
				return fmt.Errorf("re-prompting %s after rate-limit reset: %w", p.Label, err)
			}
		}
		if onContinued != nil {
			onContinued()
		}
		turnWait := SmartZonePollMs * time.Millisecond
		if d.TakeRateLimitRelease != nil {
			turnWait = rateLimitServerPoll
		}
		markCleared := false
		for {
			if serverReleased(d) {
				clearLimit()
			}
			_, err := d.Runner.Wait(p.SessionOrDefault(), waitStates, turnWait)
			if err == nil {
				break
			}
			if !errors.Is(err, agentrunner.ErrTimeout) {
				return err
			}
			// A full wait passed: an agent that works and reads as not limited has
			// recovered, so it stops holding back new claims before its turn ends.
			// A failed read keeps the mark.
			if !markCleared && onRateLimit != nil && working(d, p) {
				if _, limited, _, rerr := RunnerRateLimit(d, p); rerr == nil && !limited {
					clearLimit()
					markCleared = true
				}
			}
		}
		var limited bool
		resetAt, limited, _, _ = RunnerRateLimit(d, p)
		if !limited {
			break
		}
		// The reset already waited for tells nothing new, and it is past: poll
		// instead of re-prompting with no sleep.
		if resetAt.Equal(waitedFor) {
			resetAt = time.Time{}
		}
	}
	clearLimit()
	p.EventSink().IterationResumed(p.Ticket, p.Label, runlog.PauseRateLimit)
	ev := p.AgentEvent(string(events.Resumed), sessionID, "")
	ev.WaitedSeconds = int(slept / time.Second)
	return runlog.AppendEvent(p.ScratchDir, p.EpicName, ev)
}
