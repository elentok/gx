package rigs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/transcript"
)

// DetectWait bounds the waits of the Claude login tests.
const DetectWait = 30 * time.Second

// WatchLogin turns the login checks on over fake and keeps the schedule out, so
// that only a report starts a test request.
func WatchLogin(fake *claudefake.Fake) func(*server.Config) {
	return func(c *server.Config) {
		servertest.WithClaudeLogin(fake)(c)
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	}
}

// WaitLoginKnown waits for the server's first answer about the Claude login.
func WaitLoginKnown(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, DetectWait, "a known Claude login", func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return s.Known, string(s.State)
	})
}

// HangTests holds every test request open until the fake's API answer changes.
// The agents' turns still succeed: a fake that is already logged out fails the
// launch itself.
func HangTests(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIHang })
}

// TestRequests is the number of test requests so far.
func TestRequests(fake *claudefake.Fake) (n int) {
	for _, c := range fake.Calls() {
		if c.Program == "claude" && len(c.Args) > 0 && c.Args[0] == "-p" {
			n++
		}
	}
	return n
}

// EndTurnWith makes lines the end of the turn's transcript, in the file under
// HOME that the run reads, and returns that file.
func EndTurnWith(t *testing.T, h *servertest.Harness, p *servertest.Turn, lines ...string) string {
	t.Helper()
	p.Transcript("working")
	files, err := filepath.Glob(filepath.Join(h.Env("HOME"), ".claude", "projects", transcript.Slugify(p.Cwd), "*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Errorf("transcripts of %s = %v, %v; want one", p.Cwd, files, err)
		return ""
	}
	servertest.AppendLines(t, files[0], lines...)
	return files[0]
}

// EndCodexTurnWith ends the one Codex agent's open turn, with line in the file a
// Claude transcript of the same conversation would be. Without that file the
// absence of a report would prove nothing: there would be nothing to read.
func EndCodexTurnWith(t *testing.T, h *servertest.Harness, cwd, line string) {
	t.Helper()
	glob := filepath.Join(h.Env("HOME"), ".codex", "sessions", "*", "*", "*", "rollout-*.jsonl")
	// The fake drops a finish that arrives before its turn started.
	WaitFileHas(t, glob, "task_started")
	rollouts, err := filepath.Glob(glob)
	if err != nil || len(rollouts) != 1 {
		t.Fatalf("rollouts = %v, %v; want one", rollouts, err)
	}
	const prefix = "rollout-2006-01-02T15-04-05-"
	conv := strings.TrimSuffix(filepath.Base(rollouts[0])[len(prefix):], ".jsonl")
	path := transcript.PathIn(h.Env("HOME"), cwd, conv)
	testutil.WriteFile(t, filepath.Dir(path), filepath.Base(path), line+"\n")
	if err := agentfake.SendProgramControl(conv, agentfake.Control{Action: agentfake.ActionFinish}); err != nil {
		t.Fatal(err)
	}
}

// CommitAndEndWith is a turn that commits, reports finished and ends with line.
func CommitAndEndWith(t *testing.T, line string) func(*servertest.SchedFixture, *servertest.Turn, string) {
	return func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		servertest.CommitWork(t, p, id)
		ReportFinished(t, f, id)
		EndTurnWith(t, f.H, p, line)
	}
}

// ReportFinished sends the finish report before the error, so no Login hold
// starts and the run's outcome is the finish checks'.
func ReportFinished(t *testing.T, f *servertest.SchedFixture, id string) {
	servertest.ReportIteration(t, f.TicketFile(t, id), "finished")
}

// WaitHolds waits for n holds of the given kind in the run log.
func WaitHolds(t *testing.T, f *servertest.SchedFixture, kind events.Type, n int) {
	t.Helper()
	scratch := filepath.Dir(filepath.Dir(f.Issues))
	servertest.WaitState(t, DetectWait, fmt.Sprintf("%d %s events", n, kind), func() (bool, string) {
		log, _, err := runlog.ReadEvents(scratch, servertest.SchedEpic)
		held := 0
		for _, e := range log {
			if e.Type == string(kind) {
				held++
			}
		}
		return held >= n, fmt.Sprintf("%d holds, %v", held, err)
	})
}

// WaitFileHas waits for the one file glob matches to hold want.
func WaitFileHas(t *testing.T, glob, want string) {
	t.Helper()
	servertest.WaitState(t, DetectWait, glob+" with "+want, func() (bool, string) {
		matches, _ := filepath.Glob(glob)
		if len(matches) != 1 {
			return false, fmt.Sprint(matches)
		}
		body, err := os.ReadFile(matches[0])
		return strings.Contains(string(body), want), fmt.Sprintf("%v\n%s", err, body)
	})
}
