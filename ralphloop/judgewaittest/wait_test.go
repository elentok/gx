// Package judgewaittest tests the finish wait on a blocked Judge. It is apart
// from ralphloop, whose tests are at their size limit.
package judgewaittest

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/ralphloop/supervise"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const (
	label  = "iter-01"
	prompt = "Bash: rm -rf x"
	ticket = "---\nid: \"01\"\nstatus: claimed\ntype: judge\n---\n# A\n"
)

type blockedJudge struct {
	deps   deps.Deps
	runner *runnerfake.Runner
	one    ralphloop.OneIteration
	sleeps []time.Duration
	// onSleep runs when the wait sleeps (the dwell).
	onSleep func()
}

func newBlockedJudge(t *testing.T, kind agent.AgentKind, choice agentrunner.Choice) *blockedJudge {
	t.Helper()
	scratchDir := fixture.WriteEpic(t, "epic", map[string]string{"01-a.md": ticket})
	j := &blockedJudge{runner: fakes.IdleRunner(label)}
	j.runner.SetState(label, agentrunner.StateBlocked, prompt)
	j.deps = deps.Deps{Runner: j.runner, Sleep: func(d time.Duration) {
		j.sleeps = append(j.sleeps, d)
		if j.onSleep != nil {
			j.onSleep()
		}
	}}
	j.one = ralphloop.OneIteration{
		Agent: kind, Runner: choice, Epic: "epic", ScratchDir: scratchDir,
		Ticket: tickets.Ticket{Identifier: "01", Type: string(schema.TypeJudge), Path: filepath.Join(scratchDir, "epic", "issues", "01-a.md")},
	}
	return j
}

func (j *blockedJudge) wait() error {
	return ralphloop.WaitIterationFinished(j.deps, j.one, ralphloop.IterationWorktree{Label: label}, agentrunner.Session{Label: label, ID: "pane-1"})
}

// wantFailed checks that the wait failed the Judge with an ordinary error that
// carries reason and no hint, and wrote no pause.
func (j *blockedJudge) wantFailed(t *testing.T, reason string) {
	t.Helper()
	err := j.wait()
	var paused *supervise.BlockedPausedError
	if err == nil || errors.As(err, &paused) {
		t.Fatalf("err = %v, want an ordinary error", err)
	}
	if !strings.Contains(err.Error(), reason) {
		t.Errorf("err = %q, want the reason %q", err, reason)
	}
	for _, hint := range []string{"answer", "Retry", "interrupt"} {
		if strings.Contains(err.Error(), hint) {
			t.Errorf("err = %q, want no %q hint", err, hint)
		}
	}
	evs, _, err := runlog.ReadEvents(j.one.ScratchDir, j.one.Epic)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range evs {
		if e.Type == string(events.Paused) {
			t.Errorf("paused event %+v, want none", e)
		}
	}
}

func TestWaitIterationFinished_JudgeBlockedHeadlessFailsAtOnce(t *testing.T) {
	j := newBlockedJudge(t, agent.AgentClaude, agentrunner.ChoiceHeadless)
	j.wantFailed(t, prompt)
	if len(j.sleeps) != 0 {
		t.Errorf("sleeps = %v, want none", j.sleeps)
	}
}

func TestWaitIterationFinished_JudgeBlockedDwellingRunnersFailAfterOneDwell(t *testing.T) {
	for name, kind := range map[string]agent.AgentKind{"pty claude": agent.AgentClaude, "pty codex": agent.AgentCodex} {
		t.Run(name, func(t *testing.T) {
			j := newBlockedJudge(t, kind, agentrunner.ChoicePTY)
			j.wantFailed(t, prompt)
			if !slices.Equal(j.sleeps, []time.Duration{supervise.BlockedDwellMs * time.Millisecond}) {
				t.Errorf("sleeps = %v, want one dwell", j.sleeps)
			}
		})
	}
}

func TestWaitIterationFinished_JudgeBlockedClearsInTheDwell(t *testing.T) {
	j := newBlockedJudge(t, agent.AgentCodex, agentrunner.ChoicePTY)
	j.onSleep = func() { j.runner.SetState(label, agentrunner.StateIdle, "") }
	if err := j.wait(); err != nil {
		t.Fatalf("err = %v, want the wait to finish", err)
	}
}

func TestWaitIterationFinished_JudgeBlockedOnAnErrorNamesIt(t *testing.T) {
	j := newBlockedJudge(t, agent.AgentClaude, agentrunner.ChoiceHeadless)
	j.runner.SetErrored(label, "API overloaded")
	j.wantFailed(t, "API overloaded")
}

func TestWaitIterationFinished_JudgeBlockedAfterItsResultFinishes(t *testing.T) {
	j := newBlockedJudge(t, agent.AgentClaude, agentrunner.ChoiceHeadless)
	finished := strings.Replace(ticket, "type: judge\n", "type: judge\niteration_status: finished\n", 1)
	if err := os.WriteFile(j.one.Ticket.Path, []byte(finished), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := j.wait(); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
}
