package loginwait

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/ralphloop"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/deps"
	"github.com/elentok/gx/ralphloop/internal/fakes"
	"github.com/elentok/gx/ralphloop/internal/fixture"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

type loginRecorder []claudeauth.AgentError

func (l *loginRecorder) ReportAgentError(e claudeauth.AgentError) bool {
	*l = append(*l, e)
	return true
}

// recordingLogin is a deps.LoginReporter that only records.
type recordingLogin struct {
	deps.LoginReporter
	got *loginRecorder
}

func (r recordingLogin) ReportAgentError(e claudeauth.AgentError) bool {
	return r.got.ReportAgentError(e)
}

func (r recordingLogin) Snapshot() claudeauth.Snapshot { return claudeauth.Snapshot{} }

func (l loginRecorder) keys() []string {
	var out []string
	for _, e := range l {
		out = append(out, e.Key)
	}
	return out
}

func authFailed(status int) claudeauth.AgentError {
	return claudeauth.NewAgentError("t.jsonl", "line-1", "authentication_failed", "", status, time.Time{})
}

// idleIteration is an idle agent on a ticket with the given extra frontmatter,
// with a login recorder in its deps.
func idleIteration(t *testing.T, front string) (deps.Deps, *runnerfake.Runner, ralphloop.OneIteration, *loginRecorder) {
	t.Helper()
	dir := fixture.WriteEpic(t, "epic", map[string]string{
		"01-a.md": "---\nid: \"01\"\nstatus: claimed\ntype: implement\n" + front + "---\n# A\n",
	})
	r := fakes.IdleRunner("iter-01")
	got := &loginRecorder{}
	d := deps.Deps{Runner: r, Sleep: func(time.Duration) {}, ClaudeLogin: recordingLogin{got: got}}
	one := ralphloop.OneIteration{
		Agent: agent.AgentClaude, Epic: "epic", ScratchDir: dir,
		Ticket: tickets.Ticket{Identifier: "01", Path: filepath.Join(dir, "epic", "issues", "01-a.md")},
	}
	return d, r, one, got
}

func wait(d deps.Deps, one ralphloop.OneIteration, cwd string) error {
	w := ralphloop.IterationWorktree{Label: "iter-01", Path: cwd}
	return ralphloop.WaitIterationFinished(d, one, w, agentrunner.Session{Label: "iter-01", ID: "pane-1"})
}

const finished = "iteration_status: finished\n"

// A login error changes no outcome: every case still finishes.
func TestClaudeLoginReportedByAConfirmedFinish(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		agent  agent.AgentKind
		status int
		want   []string
	}{
		{name: "401", agent: agent.AgentClaude, status: 401, want: []string{"line-1"}},
		{name: "403", agent: agent.AgentClaude, status: 403},
		{name: "codex", agent: agent.AgentCodex, status: 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d, r, one, got := idleIteration(t, finished)
			one.Agent = tc.agent
			r.SetTurnError("iter-01", authFailed(tc.status))
			if err := wait(d, one, ""); err != nil {
				t.Fatalf("WaitIterationFinished: %v", err)
			}
			if !slices.Equal(got.keys(), tc.want) {
				t.Errorf("reported keys = %q, want %q", got.keys(), tc.want)
			}
		})
	}
}

// A PTY runner has no TurnErrorReader, so the transcript answers. A later wait
// reads the same line and reports it under the same Key.
func TestClaudeLoginReadFromTheTranscriptKeepsItsKey(t *testing.T) {
	t.Parallel()
	home, cwd := t.TempDir(), "/repo/iter-01"
	path := transcript.PathIn(home, cwd, "sess-1")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"assistant","uuid":"e7","timestamp":"2026-10-11T07:02:00.000Z","isApiErrorMessage":true,"error":"authentication_failed","apiErrorStatus":401}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	d, r, one, got := idleIteration(t, finished)
	d.Runner = struct{ agentrunner.Runner }{r}
	d.ReadTurnError = deps.DefaultDepsWithOverrides(deps.DepsOverrides{Home: home}).ReadTurnError

	for range 2 {
		if err := wait(d, one, cwd); err != nil {
			t.Fatalf("WaitIterationFinished: %v", err)
		}
	}
	if want := []string{"e7", "e7"}; !slices.Equal(got.keys(), want) {
		t.Errorf("reported keys = %q, want %q", got.keys(), want)
	}
}

// diedRunner answers Status until the first Wait, which finds the session dead.
type diedRunner struct {
	*runnerfake.Runner
	err  error
	dead bool
}

func (r *diedRunner) Wait(agentrunner.Session, []agentrunner.State, time.Duration) (agentrunner.Status, error) {
	r.dead = true
	return agentrunner.Status{}, r.err
}

func (r *diedRunner) Status(s agentrunner.Session) (agentrunner.Status, error) {
	if r.dead {
		return agentrunner.Status{}, r.err
	}
	return r.Runner.Status(s)
}

// A died session still reports, from the session id it gave while it lived, and
// the wait still fails with the died error.
func TestClaudeLoginReportedByADiedSession(t *testing.T) {
	t.Parallel()
	died := errors.New("session died")
	d, r, one, got := idleIteration(t, "")
	d.Runner = struct{ agentrunner.Runner }{&diedRunner{Runner: r, err: died}}
	var readSession string
	d.ReadTurnError = func(_, sessionID string) (claudeauth.AgentError, bool, error) {
		readSession = sessionID
		return authFailed(401), true, nil
	}
	if err := wait(d, one, ""); !errors.Is(err, died) {
		t.Errorf("err = %v, want the died error", err)
	}
	if want := []string{"line-1"}; !slices.Equal(got.keys(), want) || readSession != "sess-1" {
		t.Errorf("reported keys = %q from session %q, want %q from sess-1", got.keys(), readSession, want)
	}
}
