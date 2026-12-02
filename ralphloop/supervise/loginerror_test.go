package supervise

import (
	"errors"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/transcript"
)

type countingLogin struct {
	deps.LoginReporter
	reports int
}

// Never fresh, so no Login hold starts.
func (c *countingLogin) ReportAgentError(claudeauth.AgentError) bool {
	c.reports++
	return false
}

func (c *countingLogin) Snapshot() claudeauth.Snapshot { return claudeauth.Snapshot{} }

type deadWaitRunner struct {
	*runnerfake.Runner
	err error
}

func (r deadWaitRunner) Wait(agentrunner.Session, []agentrunner.State, time.Duration) (agentrunner.Status, error) {
	return agentrunner.Status{}, r.err
}

// The finish wait reports a login error both when it confirms the finish and
// when the session dies, and its own result does not change.
func TestClaudeLoginReportedByWaitForFinish(t *testing.T) {
	t.Parallel()
	died := errors.New("session died")
	for _, tc := range []struct {
		name string
		died error
	}{{name: "confirmed"}, {name: "died", died: died}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var sleeps int
			d := fakes.IdleBackgroundTaskDeps(func(string, string) (transcript.BackgroundTaskReading, error) {
				return transcript.BackgroundTaskReading{}, nil
			}, &sleeps)
			r := fakes.IdleRunner("iter-30")
			r.SetTurnError("iter-30", claudeauth.NewAgentError("t.jsonl", "line-1", "authentication_failed", "", 401, time.Time{}))
			d.Runner = r
			if tc.died != nil {
				d.Runner = deadWaitRunner{Runner: r, err: tc.died}
			}
			var reports countingLogin
			d.ClaudeLogin = &reports
			err := WaitForFinish(d, backgroundTaskGateParams(fixture.EpicScratchDir(t, "epic")), "sess-30")
			if !errors.Is(err, tc.died) {
				t.Errorf("WaitForFinish = %v, want %v", err, tc.died)
			}
			if reports.reports != 1 {
				t.Errorf("reports = %d, want 1", reports.reports)
			}
		})
	}
}
