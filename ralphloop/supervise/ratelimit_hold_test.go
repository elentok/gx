package supervise

import (
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/ralphloop/deps"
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

func TestHoldRateLimit_SamePastResetSleepsBetweenPrompts(t *testing.T) {
	fake := runnerfake.NewRunner()
	fake.PromptState = agentrunner.StateIdle
	s, err := fake.Start(agentrunner.StartOptions{Label: "iter-01"})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	reset := now.Add(-time.Hour)
	fake.SetRateLimit(s.Label, reset)
	var sleeps []time.Duration
	d := deps.Deps{
		Runner: &clearLimitRunner{Runner: fake, clearAfter: 3},
		Now:    func() time.Time { return now },
		Sleep:  func(dur time.Duration) { sleeps = append(sleeps, dur) },
	}
	p := LaunchParams{Label: s.Label, Session: s, ScratchDir: t.TempDir(), EpicName: "e"}

	if err := HoldRateLimit(d, nil, p, RunnerFinishStates, reset); err != nil {
		t.Fatal(err)
	}

	if got := fake.Prompts(s.Label); !slices.Equal(got, []string{"continue", "continue", "continue"}) {
		t.Errorf("prompts = %q, want three continues", got)
	}
	// None before the first prompt: a past reset continues at once.
	if want := []time.Duration{RateLimitPollInterval, RateLimitPollInterval}; !slices.Equal(sleeps, want) {
		t.Errorf("sleeps = %v, want %v", sleeps, want)
	}
}
