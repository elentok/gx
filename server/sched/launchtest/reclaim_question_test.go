package launchtest_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// askedRun is a staged iteration whose agent asked a question and then died.
type askedRun struct {
	// head is the worktree's HEAD ahead of the restart.
	head string
}

// ask logs question as the ticket's open one.
func (a *askedRun) ask(question ticketlog.LogEvent) beforeRestart {
	return func(t *testing.T, wtPath, ticketPath string) {
		t.Helper()
		a.head = servertest.GitOut(t, wtPath, "rev-parse", "HEAD")
		question.Type = ticketlog.EventPauseQuestion
		question.Summary, question.Handoff = "which?", "h"
		if _, err := ticketlog.AppendLog(ticketPath, question); err != nil {
			t.Fatal(err)
		}
	}
}

var agentQuestion = ticketlog.LogEvent{By: "agent"}

// assertPausedOnQuestion waits for the reclaim to end, then checks it left the
// ticket paused as kind with the question open, the work in place and pauses
// run-log pause events.
func assertPausedOnQuestion(t *testing.T, h *servertest.Harness, store, repo, wtPath, ticketPath string, kind events.Kind, pauses int) {
	t.Helper()
	<-h.Server.StartupDone()
	tk, err := schema.ParseTicket(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	want := schema.PausedReason(string(kind), schema.PauseClassAnswer)
	if tk.Status != schema.StatusPaused || tk.PauseReason != want {
		t.Errorf("ticket = %s %q, want paused %q", tk.Status, tk.PauseReason, want)
	}
	log, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		t.Fatal(err)
	}
	if q := ticketlog.OpenQuestion(log); q == nil || q.Summary != "which?" {
		t.Errorf("open question = %+v, want the asked one", q)
	}
	logged, _, err := runlog.ReadEvents(filepath.Join(store, "proj"), "epic-a")
	if err != nil {
		t.Fatal(err)
	}
	count := map[string]int{}
	for _, ev := range logged {
		count[ev.Type]++
	}
	if count[string(events.Paused)] != pauses || count[string(events.ClaimReopened)] != 0 {
		t.Errorf("run-log events = %v, want %d paused and no claim-reopened", count, pauses)
	}
	if _, err := os.Stat(wtPath); err != nil {
		t.Errorf("worktree gone: %v", err)
	}
	if _, err := git.RevParse(repo, "ralph-loop/epic-a-item-01"); err != nil {
		t.Errorf("iteration branch gone: %v", err)
	}
}

// answerAndRelaunch answers the open question, queues the ticket again and
// waits for the new launch.
func answerAndRelaunch(t *testing.T, h *servertest.Harness, ticketPath string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err := h.Client.Tickets.Answer(ctx, wire.QueueRequest{Address: "proj:epic-a/01", Text: "go"})
	if err != nil || res.Outcome != wire.OutcomeQueued {
		t.Fatalf("answer: %+v, %v", res, err)
	}
	waitStatus(t, ticketPath, schema.StatusOpen)
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	for ev := range evs {
		if ev.Type == wire.EventIterationStarted {
			waitStatus(t, ticketPath, schema.StatusClaimed)
			return
		}
	}
	t.Fatalf("no %s event", wire.EventIterationStarted)
}

// assertWorkKept checks the relaunch left the dead agent's work in wtPath.
func (a *askedRun) assertWorkKept(t *testing.T, wtPath string, wantFile bool) {
	t.Helper()
	if head := servertest.GitOut(t, wtPath, "rev-parse", "HEAD"); head != a.head {
		t.Errorf("HEAD = %s, want %s", head, a.head)
	}
	if _, err := os.Stat(filepath.Join(wtPath, "agent.txt")); wantFile && err != nil {
		t.Errorf("agent's work gone: %v", err)
	}
}

// Large: a dead claim with an open question could be relaunched over the answer or lose the agent's work, which needs a real restart and a real worktree with its commit or edit.
func TestReclaim_DeadClaimWithOpenQuestionWaitsForTheAnswer(t *testing.T) {
	t.Parallel()
	for name, work := range map[string]func(*testing.T, string){"no work": noWork, "commit": commitAgentWork, "edit": editAgentWork} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runnerShapes(t, func(t *testing.T, headless bool) {
				var asked askedRun
				h, store, repo, wtPath, ticketPath := restartDeadAfter(t, headless, work, asked.ask(agentQuestion))
				assertPausedOnQuestion(t, h, store, repo, wtPath, ticketPath, events.SelfReported, 1)
				answerAndRelaunch(t, h, ticketPath)
				asked.assertWorkKept(t, wtPath, name != "no work")
				// Only the pty harness records launches here; the fake runner's
				// directory is checked by the other two paths.
				if !headless {
					starts := h.Starts()
					if len(starts) != 1 {
						t.Fatalf("starts = %+v, want one", starts)
					}
					assertSameDir(t, starts[0].Cwd, wtPath)
				}
			})
		})
	}
}

func TestReclaim_UnbuildableRunnerWithOpenQuestionWaitsForTheAnswer(t *testing.T) {
	t.Parallel()
	for name, work := range map[string]func(*testing.T, string){"no work": noWork, "edit": editAgentWork} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var asked askedRun
			h, configured, store, repo, wtPath, ticketPath := restartUnbuildableAfter(t, "gone", func(p string) { work(t, p) }, asked.ask(agentQuestion))
			assertPausedOnQuestion(t, h, store, repo, wtPath, ticketPath, events.SelfReported, 1)
			answerAndRelaunch(t, h, ticketPath)
			asked.assertWorkKept(t, wtPath, name != "no work")
			assertLaunchedIn(t, configured, wtPath)
		})
	}
}

func TestReclaim_LaunchingAgentWithOpenQuestionWaitsForTheAnswer(t *testing.T) {
	t.Parallel()
	var asked askedRun
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	fake := servertest.NewHeadlessFake(nativerunner.VerdictFinished)
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake))
	wtPath, ticketPath := leaveIterationWith(t, h, store, repo, "fake", func(string) {})
	asHeadlessRun(t, h)
	markLaunching(t, h)
	asked.ask(agentQuestion)(t, wtPath, ticketPath)
	h.Restart(t)

	assertPausedOnQuestion(t, h, store, repo, wtPath, ticketPath, events.SelfReported, 1)
	if stopped := fake.Stopped(); !slices.Equal(stopped, []string{"p1"}) {
		t.Errorf("stopped %v, want p1", stopped)
	}
	answerAndRelaunch(t, h, ticketPath)
	asked.assertWorkKept(t, wtPath, false)
	assertLaunchedIn(t, fake, wtPath)
}

func TestReclaim_DeadClaimKeepsTheQuestionsOwnPauseKind(t *testing.T) {
	t.Parallel()
	var asked askedRun
	question := ticketlog.LogEvent{By: "gx", PauseKind: string(events.ZeroCommit)}
	h, store, repo, wtPath, ticketPath := restartDeadAfter(t, true, noWork, asked.ask(question))
	assertPausedOnQuestion(t, h, store, repo, wtPath, ticketPath, events.ZeroCommit, 1)
}

func TestReclaim_AlreadyPausedOnQuestionGetsNoSecondPause(t *testing.T) {
	t.Parallel()
	runnerShapes(t, func(t *testing.T, headless bool) {
		h, store, repo, wtPath, ticketPath := restartDeadAfter(t, headless, noWork, func(t *testing.T, _, ticketPath string) {
			servertest.PauseWithQuestion(t, ticketPath, "")
		})
		assertPausedOnQuestion(t, h, store, repo, wtPath, ticketPath, events.SelfReported, 0)
	})
}

// assertLaunchedIn checks fake started the ticket's agent once, in dir.
func assertLaunchedIn(t *testing.T, fake *headlessFake, dir string) {
	t.Helper()
	cwds := fake.StartCwds("epic-a-iter-01")
	if len(cwds) != 1 {
		t.Fatalf("launch dirs = %v, want one", cwds)
	}
	assertSameDir(t, cwds[0], dir)
}

func assertSameDir(t *testing.T, got, want string) {
	t.Helper()
	g, gErr := os.Stat(got)
	w, wErr := os.Stat(want)
	if gErr != nil || wErr != nil || !os.SameFile(g, w) {
		t.Errorf("launched in %q, want %q (%v, %v)", got, want, gErr, wErr)
	}
}
