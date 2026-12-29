package loginflows_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
	"github.com/elentok/gx/testutil/runnerfake"
)

const (
	queueLabel    = servertest.SchedEpic + "-iter-01"
	resolverLabel = "conflict-01a"

	// firstPromptWait is how long an agent's first launch may take on a loaded
	// machine. rigs.DetectWait stays the wait of every other step.
	firstPromptWait = 60 * time.Second
)

// resumingRunners are the runner names that can resume a Claude conversation,
// each with the way its agent process is found dead.
var resumingRunners = []struct {
	name string
	die  func(r rigs.NamedFake, label string)
}{
	{"pty", func(r rigs.NamedFake, label string) {
		r.SetCallErr(label, agentrunner.SessionDied("exit status 1"))
	}},
	{"headless", func(r rigs.NamedFake, label string) { r.Finish(label) }},
}

// resumeRig is a queued ticket on a fake runner, driven by hand.
type resumeRig struct {
	f    *servertest.SchedFixture
	r    rigs.NamedFake
	fake *claudefake.Fake
	evs  <-chan wire.Event
	ctx  context.Context
}

// startResumeRig queues the ticket and waits for its agent's first prompt.
// wrap, when non-nil, replaces the runner the server gets.
func startResumeRig(t *testing.T, runner string, wrap func(rigs.NamedFake) agentrunner.Runner, opts ...func(*server.Config)) resumeRig {
	t.Helper()
	g := resumeRig{r: rigs.NewNamedFake(runnerfake.NewRunner(), runner), fake: claudefake.New(t)}
	var used agentrunner.Runner = g.r
	if wrap != nil {
		used = wrap(g.r)
	}
	g.f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, nil,
		append([]func(*server.Config){rigs.WatchLogin(g.fake), servertest.WithRunner(used)}, opts...)...)
	t.Cleanup(g.r.StopAll)
	rigs.WaitLoginKnown(t, g.f.H)
	rigs.HangTests(g.fake)
	// A first launch that takes all of firstPromptWait still leaves the later
	// steps their DetectWait.
	ctx, cancel := context.WithTimeout(context.Background(), firstPromptWait+rigs.DetectWait)
	t.Cleanup(cancel)
	g.ctx = ctx
	g.evs = g.f.QueueEpic(ctx, t, "01")
	g.waitPrompted(t, queueLabel)
	return g
}

// waitPrompted waits for exactly one prompt to label's agent, and on a timeout
// prints what the wait saw.
func (g resumeRig) waitPrompted(t *testing.T, label string) {
	t.Helper()
	servertest.WaitState(t, firstPromptWait, "the prompt of "+label, func() (bool, string) {
		prompts := g.r.Prompts(label)
		run, tracked := g.f.H.Server.Registry().Tracked(heldAddress)
		var hold any
		if tracked {
			hold = run.LoginHold
		}
		return len(prompts) == 1, fmt.Sprintf("starts %d, prompts %q, tracked %v, hold %+v, login %+v\nserver log:\n%s",
			len(g.r.StartOptions(label)), prompts, tracked, hold, g.f.H.Server.ClaudeLogin().Snapshot(), g.f.H.LogTail(30))
	})
}

// turn is label's latest agent, for the helpers that work in its worktree.
func (g resumeRig) turn(label string) *servertest.Turn {
	cwds := g.r.StartCwds(label)
	return &servertest.Turn{Cwd: cwds[len(cwds)-1]}
}

// clash finishes the ticket's work so that it conflicts, and waits for the
// merge-conflict agent.
func (g resumeRig) clash(t *testing.T) {
	t.Helper()
	rigs.CommitAndClash(t, g.f, g.turn(queueLabel))
	rigs.ReportFinished(t, g.f, "01")
	g.r.Finish(queueLabel)
	g.waitPrompted(t, resolverLabel)
}

// holdDead ends label's turn on a login error, with its process dead, and
// checks that nothing restarts it while the login is blocking.
func (g resumeRig) holdDead(t *testing.T, label string, die func(rigs.NamedFake, string)) {
	t.Helper()
	g.r.SetTurnError(label, claudeauth.AgentError{Key: "e1", Name: "authentication_error", Status: 401})
	die(g.r, label)
	rigs.WaitHolds(t, g.f, events.LoginHeld, 1)

	failThenKeepHeld(g.ctx, t, g.f.H, g.fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)

	assertHeld(t, g.f.H, heldAddress, g.f.TicketFile(t, "01"), "authentication_error")
	if ids := g.r.ResumeIDs(label); len(ids) != 1 {
		t.Fatalf("starts while blocking = %q, want only the first", ids)
	}
}

// assertRestarted releases the login and checks how label came back: resumed
// with "continue", or after a failed resume fresh with its first prompt.
func (g resumeRig) assertRestarted(t *testing.T, label string, resumeFails bool) {
	t.Helper()
	first := g.r.Prompts(label)[0]
	session := g.r.StartOptions(label)
	cwd := session[0].Cwd
	branch := servertest.GitOut(t, cwd, "branch", "--show-current")
	// The fake numbers sessions across labels: the first agent is session-1 and
	// the merge-conflict agent after it session-2.
	id := "session-1"
	if label == resolverLabel {
		id = "session-2"
	}

	succeedTest(g.ctx, t, g.f.H, g.fake)

	wantIDs, wantPrompt := []string{"", id}, "continue"
	if resumeFails {
		wantIDs, wantPrompt = []string{"", id, ""}, first
	}
	servertest.WaitState(t, rigs.DetectWait, "the restarted agent's prompt", func() (bool, string) {
		ids, prompts := g.r.ResumeIDs(label), g.r.Prompts(label)
		return slices.Equal(ids, wantIDs) && slices.Equal(prompts, []string{wantPrompt}),
			strings.Join(ids, ",") + " | " + strings.Join(prompts, ",")
	})
	for _, got := range g.r.StartCwds(label) {
		if got != cwd {
			t.Errorf("start cwd = %q, want %q", got, cwd)
		}
	}
	if got := servertest.GitOut(t, cwd, "branch", "--show-current"); got != branch {
		t.Errorf("branch = %q, want %q", got, branch)
	}
}

// completes ends label's restarted turn and waits for the merge.
func (g resumeRig) completes(t *testing.T, label string) {
	t.Helper()
	g.r.SetTurnError(label, claudeauth.AgentError{})
	g.r.Finish(label)
	servertest.WaitForEvent(g.ctx, t, g.evs, wire.EventRootCompleted, "")
	g.f.AssertMerged(t, "01")
}

var resumeOutcomes = []struct {
	name  string
	fails bool
}{{"resumed", false}, {"resume fails", true}}

// Large: the server could resume a dead agent in the wrong worktree, or not start it fresh when resume fails;
// the hold's unit tests use a stand-in for that resume.
func TestClaudeLoginHoldRestartsADeadQueueAgent(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
		for _, outcome := range resumeOutcomes {
			t.Run(runner.name+"/"+outcome.name, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, runner.name, nil)
				if outcome.fails {
					g.r.ResumeErr = errors.New("no conversation found")
				}
				g.holdDead(t, queueLabel, runner.die)

				g.assertRestarted(t, queueLabel, outcome.fails)

				servertest.CommitWork(t, g.turn(queueLabel), "01")
				rigs.ReportFinished(t, g.f, "01")
				g.completes(t, queueLabel)
			})
		}
	}
}

// Large: a dead resolver could restart outside the feature worktree or lose the open cherry-pick; only a real
// git conflict runs the merge path's resume.
func TestClaudeLoginHoldRestartsADeadMergeConflictAgent(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
		for _, outcome := range resumeOutcomes {
			t.Run(runner.name+"/"+outcome.name, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, runner.name, nil)
				g.clash(t)
				if outcome.fails {
					g.r.ResumeErr = errors.New("no conversation found")
				}
				g.holdDead(t, resolverLabel, runner.die)

				g.assertRestarted(t, resolverLabel, outcome.fails)

				feature := g.f.FeatureWorktree(t)
				servertest.GitOut(t, feature, "rev-parse", "-q", "--verify", "CHERRY_PICK_HEAD")
				turn := g.turn(resolverLabel)
				if got, want := servertest.GitOut(t, turn.Cwd, "rev-parse", "--show-toplevel"), servertest.GitOut(t, feature, "rev-parse", "--show-toplevel"); got != want {
					t.Fatalf("conflict agent restarted in %q, want the feature worktree %q", got, want)
				}
				rigs.ResolveClash(t, turn)
				g.completes(t, resolverLabel)
			})
		}
	}
}

// Large: a held session that gx stopped could be taken for a dead one and restarted on login success; only the
// real scheduler races the stop against the release.
func TestClaudeLoginHoldDoesNotRestartASessionGxStopped(t *testing.T) {
	t.Parallel()
	// The pause must not need a working login. A login that works at once is
	// where a session taken for a died one gets restarted.
	logins := []struct {
		name        string
		worksAtOnce bool
	}{{"login still failing", false}, {"login works at once", true}}
	for _, runner := range resumingRunners {
		for _, login := range logins {
			t.Run(runner.name+"/"+login.name, func(t *testing.T) {
				t.Parallel()
				g := startResumeRig(t, runner.name, nil)
				g.holdDead(t, queueLabel, runner.die)
				session, live, err := g.r.Find(queueLabel)
				if err != nil || !live {
					t.Fatalf("find held session = %v, %v", live, err)
				}
				ticket := g.f.TicketFile(t, "01")

				if err := g.r.Stop(session); err != nil {
					t.Fatal(err)
				}

				if login.worksAtOnce {
					succeedTest(g.ctx, t, g.f.H, g.fake)
					servertest.WaitState(t, rigs.DetectWait, "a pause or a restart", func() (bool, string) {
						body := servertest.ReadFile(t, ticket)
						return strings.Contains(body, "status: paused") || len(g.r.ResumeIDs(queueLabel)) > 1, body
					})
				} else {
					rigs.WaitFileHas(t, ticket, "status: paused")
					succeedTest(g.ctx, t, g.f.H, g.fake)
				}
				if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
					t.Fatalf("starts = %q, want only the first", ids)
				}
			})
		}
	}
}

// stuckResume holds a resuming Start until release, then fails it.
type stuckResume struct {
	rigs.NamedFake
	entered, release chan struct{}
}

func (s stuckResume) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	if opts.ResumeSessionID == "" {
		return s.NamedFake.Start(opts)
	}
	close(s.entered)
	<-s.release
	return agentrunner.Session{}, errors.New("cut off")
}

// Large: a resume cut off by a server stop could pause the ticket or start the agent cold; only the real stop
// path cancels a launch in flight.
func TestClaudeLoginHoldPausesNothingOnAServerStopDuringAResume(t *testing.T) {
	t.Parallel()
	for _, runner := range resumingRunners {
		t.Run(runner.name, func(t *testing.T) {
			t.Parallel()
			entered, release := make(chan struct{}), make(chan struct{})
			g := startResumeRig(t, runner.name, func(r rigs.NamedFake) agentrunner.Runner {
				return stuckResume{r, entered, release}
			})
			g.holdDead(t, queueLabel, runner.die)
			succeedTest(g.ctx, t, g.f.H, g.fake)
			select {
			case <-entered:
			case <-g.ctx.Done():
				t.Fatal("the resume did not start")
			}

			// Stop cancels the launch before it returns, so the resume fails as one
			// the stop cut off.
			err := g.f.H.Stop()
			close(release)
			if err != nil {
				t.Fatal(err)
			}
			if !g.f.H.Server.WaitSettled(10 * time.Second) {
				t.Fatal("the held run did not end with the server")
			}

			ticket := servertest.ReadFile(t, g.f.TicketFile(t, "01"))
			if !strings.Contains(ticket, "status: claimed") {
				t.Fatalf("ticket is not claimed:\n%s", ticket)
			}
			want := []string{string(events.LoginHeld)}
			if got := loginEvents(t, g.f.H, servertest.SchedEpic); !slices.Equal(got, want) {
				t.Fatalf("run log = %v, want %v", got, want)
			}
			if ids := g.r.ResumeIDs(queueLabel); len(ids) != 1 {
				t.Fatalf("starts = %q, want no cold start", ids)
			}
		})
	}
}
