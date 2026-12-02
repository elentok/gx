package sched_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/transcript"
)

const detectWait = 30 * time.Second

// watchLogin turns the login checks on over fake and keeps the schedule out, so
// that only a report starts a test request.
func watchLogin(fake *claudefake.Fake) func(*server.Config) {
	return func(c *server.Config) {
		servertest.WithClaudeLogin(fake)(c)
		c.ClaudeLogin.CheckInterval, c.ClaudeLogin.BlockedCheckInterval = time.Hour, time.Hour
	}
}

func waitLoginKnown(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, detectWait, "a known Claude login", func() (bool, string) {
		s := h.Server.ClaudeLogin().Status()
		return s.Known, string(s.State)
	})
}

// hangTests holds every test request open until failTests. The agents' turns
// still succeed: a fake that is already logged out fails the launch itself.
func hangTests(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APIHang })
}

// failTests makes the held test request, and any later one, find the login gone.
func failTests(fake *claudefake.Fake) {
	fake.Update(func(s *claudefake.State) { s.API = claudefake.APILoggedOut })
}

func testRequests(fake *claudefake.Fake) (n int) {
	for _, c := range fake.Calls() {
		if c.Program == "claude" && len(c.Args) > 0 && c.Args[0] == "-p" {
			n++
		}
	}
	return n
}

// assertLoggedOutByOneTest fails the held test request and waits for it to settle.
func assertLoggedOutByOneTest(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	failTests(fake)
	servertest.WaitState(t, detectWait, "logged out", func() (bool, string) {
		s := h.Server.ClaudeLogin().Status().State
		return s == claudelogin.StateLoggedOut, fmt.Sprintf("%s, %d test requests", s, testRequests(fake))
	})
	if n := testRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want 1", n)
	}
}

func waitSuccessfulTest(t *testing.T, h *servertest.Harness) {
	t.Helper()
	servertest.WaitState(t, detectWait, "the test request's success", func() (bool, string) {
		n := h.Server.ClaudeLogin().Snapshot().Successes
		return n >= 1, fmt.Sprintf("%d successes", n)
	})
}

// assertNothingReported proves an absence without a quiet window: a report of
// our own starts the one test request there is.
func assertNothingReported(t *testing.T, h *servertest.Harness, fake *claudefake.Fake) {
	t.Helper()
	// A report made during the run may have finished its request already.
	if n := testRequests(fake); n != 0 {
		t.Fatalf("test requests = %d before the sentinel, want 0", n)
	}
	sentinel := claudeauth.NewAgentError("sentinel.jsonl", "sentinel", "authentication_failed", "", 401, time.Time{})
	if !h.Server.ClaudeLogin().ReportAgentError(sentinel) {
		t.Fatal("the sentinel error was not fresh")
	}
	waitSuccessfulTest(t, h)
	if n := testRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want only the sentinel's", n)
	}
}

// endTurnWith makes lines the end of the turn's transcript, in the file under
// HOME that the run reads, and returns that file.
func endTurnWith(t *testing.T, h *servertest.Harness, p *servertest.Turn, lines ...string) string {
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

func commitAndEndWith(t *testing.T, line string) func(*servertest.SchedFixture, *servertest.Turn, string) {
	return func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
		servertest.CommitWork(t, p, id)
		endTurnWith(t, f.H, p, line)
	}
}

// endCodexTurnWith ends the one Codex agent's open turn, with line in the file a
// Claude transcript of the same conversation would be. Without that file the
// absence of a report would prove nothing: there would be nothing to read.
func endCodexTurnWith(t *testing.T, h *servertest.Harness, cwd, line string) {
	t.Helper()
	glob := filepath.Join(h.Env("HOME"), ".codex", "sessions", "*", "*", "*", "rollout-*.jsonl")
	// The fake drops a finish that arrives before its turn started.
	waitFileHas(t, glob, "task_started")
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

// waitFileHas waits for the one file glob matches to hold want.
func waitFileHas(t *testing.T, glob, want string) {
	t.Helper()
	servertest.WaitState(t, detectWait, glob+" with "+want, func() (bool, string) {
		matches, _ := filepath.Glob(glob)
		if len(matches) != 1 {
			return false, fmt.Sprint(matches)
		}
		body, err := os.ReadFile(matches[0])
		return strings.Contains(string(body), want), fmt.Sprintf("%v\n%s", err, body)
	})
}

func TestClaudeLoginQueueTicketLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		commitAndEndWith(t, rigs.APIError401), watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertLoggedOutByOneTest(t, f.H, fake)
}

func TestClaudeLoginPausingRunReportsAndStillPauses(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			endTurnWith(t, f.H, p, rigs.APIError401) // no commit: the run pauses
		}, watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)

	f.RunEpic(t, wire.EventIterationPaused)

	waitFileHas(t, f.TicketFile(t, "01"), "status: paused")
	assertLoggedOutByOneTest(t, f.H, fake)
}

// waitGateHolds waits for n runs to have held on a background task.
func waitGateHolds(t *testing.T, f *servertest.SchedFixture, n int) {
	t.Helper()
	scratch := filepath.Dir(filepath.Dir(f.Issues))
	servertest.WaitState(t, detectWait, fmt.Sprintf("%d background task holds", n), func() (bool, string) {
		log, _, err := runlog.ReadEvents(scratch, servertest.SchedEpic)
		held := 0
		for _, e := range log {
			if e.Type == string(events.BackgroundTaskGateHeld) {
				held++
			}
		}
		return held >= n, fmt.Sprintf("%d holds, %v", held, err)
	})
}

// The first test request never ends: a finished one saves the login state, which
// would keep the error's key even if the report itself did not.
func TestClaudeLoginSameErrorLineStartsNothingAgain(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	// A background task holds the run open after it read the error.
	now := time.Now().UTC().Format(time.RFC3339Nano)
	launch := `{"type":"assistant","uuid":"b1","timestamp":"` + now + `","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_bg","name":"Bash","input":{"command":"sleep 60","run_in_background":true}}]}}`
	started := `{"type":"user","timestamp":"` + now + `","toolUseResult":{"backgroundTaskId":"bg1"},"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_bg","content":"started"}]}}`
	notice := `{"type":"user","timestamp":"` + now + `","origin":{"kind":"task-notification"},"message":{"content":"<task-notification>\n<task-id>bg1</task-id>\n<tool-use-id>toolu_bg</tool-use-id>\n<status>completed</status>\n</task-notification>"}}`
	notice = strings.ReplaceAll(notice, "\n", `\n`)
	// The turn the notice wakes has to end, or the run keeps waiting.
	ended := `{"type":"assistant","uuid":"a2","timestamp":"` + now + `","message":{"role":"assistant","stop_reason":"end_turn","content":[{"type":"text","text":"done"}]}}`
	first := make(chan string, 1)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}, "02": {BlockedBy: []string{"01"}}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			servertest.CommitWork(t, p, id)
			if id == "01" {
				first <- endTurnWith(t, f.H, p, launch, started, rigs.APIError401)
				return
			}
			endTurnWith(t, f.H, p, rigs.APIError401)
		}, watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), detectWait)
	defer cancel()
	f.QueueEpic(ctx, t, "01")
	waitGateHolds(t, f, 1)
	servertest.WaitState(t, detectWait, "the first test request", func() (bool, string) {
		n := testRequests(fake)
		return n == 1, fmt.Sprintf("%d test requests", n)
	})

	f.H.Restart(t)
	waitLoginKnown(t, f.H)
	// A run holds only after it read the error, so a second hold proves that the
	// reattached run read the same line again.
	waitGateHolds(t, f, 2)
	evs := f.Subscribe(ctx, t)
	select {
	case path := <-first:
		servertest.AppendLines(t, path, notice, ended)
	case <-ctx.Done():
		t.Fatal("ticket 01 never took its turn")
	}

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")
	f.AssertMerged(t, "01", "02")
	if n := testRequests(fake); n != 1 {
		t.Fatalf("test requests = %d, want 1", n)
	}
}

func TestClaudeLoginOneOffLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	h, repo := rigs.StartOneOffHarness(t, watchLogin(fake))
	ticket := filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "01-*.md")
	h.OnTurn(func(p *servertest.Turn) {
		endTurnWith(t, h, p, rigs.APIError401)
		matches, err := filepath.Glob(ticket)
		if err != nil || len(matches) != 1 {
			t.Errorf("one-off tickets = %v, %v; want one", matches, err)
			return
		}
		servertest.ReportIteration(t, matches[0], "finished\ncommitless: true")
	})
	waitLoginKnown(t, h)
	hangTests(fake)
	ctx, cancel := context.WithTimeout(context.Background(), detectWait)
	defer cancel()
	res, err := h.Client.Queue.OneOff(ctx, wire.OneOffRequest{Prompt: "fix it", Cwd: repo})
	if err != nil || res.Refused {
		t.Fatalf("one-off: %+v, %v", res, err)
	}
	if _, err := h.Client.Queue.Resume(ctx); err != nil {
		t.Fatal(err)
	}

	waitFileHas(t, ticket, "status: done")
	assertLoggedOutByOneTest(t, h, fake)
}

func TestClaudeLogin403ReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		commitAndEndWith(t, rigs.APIError403), watchLogin(fake))
	waitLoginKnown(t, f.H)

	f.RunEpic(t, wire.EventRootCompleted)

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

func TestClaudeLoginCodexAgentReportsNothing(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	// Without the fake on PATH the launch finds the machine's own codex.
	codexOnPath := servertest.WithEnv("PATH=" + servertest.FakeCodexDir(t) + string(os.PathListSeparator) + os.Getenv("PATH"))
	turned := make(chan string, 1)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
			servertest.CommitWork(t, p, id)
			turned <- p.Cwd
		}, watchLogin(fake), codexOnPath)
	waitLoginKnown(t, f.H)
	ctx, cancel := context.WithTimeout(context.Background(), detectWait)
	defer cancel()
	evs := f.Subscribe(ctx, t)
	if res, err := f.H.Client.Queue.Add(ctx, "proj:epic/01", "codex"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	select {
	case cwd := <-turned:
		endCodexTurnWith(t, f.H, cwd, rigs.APIError401)
	case <-ctx.Done():
		t.Fatal("the ticket never took its turn")
	}

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "")

	f.AssertMerged(t, "01")
	assertNothingReported(t, f.H, fake)
}

func TestClaudeLoginMergeConflictAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	resolved := make(chan struct{}, 1)
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			if strings.Contains(p.Text, "gx-resolving-merge-conflicts") {
				testutil.WriteFile(t, p.Cwd, "01.txt", "01")
				testutil.MustGitExported(t, p.Cwd, "add", "01.txt")
				testutil.MustGitExported(t, p.Cwd, "-c", "core.editor=true", "cherry-pick", "--continue")
				endTurnWith(t, f.H, p, rigs.APIError401)
				resolved <- struct{}{}
				return
			}
			servertest.CommitWork(t, p, "01")
			feature := f.FeatureWorktree(t)
			testutil.WriteFile(t, feature, "01.txt", "clash")
			testutil.CommitAll(t, feature, "clash")
		}, watchLogin(fake))
	waitLoginKnown(t, f.H)
	hangTests(fake)

	f.RunEpic(t, wire.EventRootCompleted)

	if len(resolved) != 1 {
		t.Fatalf("no merge-conflict agent ran; turns = %v", f.Turns())
	}
	f.AssertMerged(t, "01")
	assertLoggedOutByOneTest(t, f.H, fake)
}

func TestClaudeLoginRecoveryAgentLoginErrorStartsOneTest(t *testing.T) {
	t.Parallel()
	fake := claudefake.New(t)
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", testutil.TempRepo(t))
	h := servertest.StartWithStore(t, store, watchLogin(fake), func(c *server.Config) {
		c.PollInterval = 50 * time.Millisecond
		c.Recovery = recovery.Catalog{Enabled: true}
	})
	h.OnTurn(func(p *servertest.Turn) { endTurnWith(t, h, p, rigs.APIError401) })
	waitLoginKnown(t, h)
	hangTests(fake)

	if err := h.Server.PauseAs("proj:epic-a/01", events.IterationError, "broken"); err != nil {
		t.Fatalf("pause: %v", err)
	}

	servertest.WaitState(t, detectWait, "a test request", func() (bool, string) {
		n := testRequests(fake)
		return n > 0, fmt.Sprintf("%d test requests", n)
	})
	assertLoggedOutByOneTest(t, h, fake)
}
