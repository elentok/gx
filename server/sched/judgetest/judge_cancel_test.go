package judgetest_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// launchGate is a runner that keeps a launch from returning: its first Start or
// Prompt, as at names, waits for release, then fails with err if it is set.
type launchGate struct {
	*runnerfake.Runner
	at               string
	err              error
	once             sync.Once
	reached, release chan struct{}
}

func (g *launchGate) wait(call string) (err error) {
	if call != g.at {
		return nil
	}
	g.once.Do(func() {
		close(g.reached)
		<-g.release
		err = g.err
	})
	return err
}

func (g *launchGate) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	if err := g.wait("start"); err != nil {
		// The fake still records the start, so a test can count it.
		g.SetStartErr(opts.Label, err)
		defer g.SetStartErr(opts.Label, nil)
	}
	return g.Runner.Start(opts)
}

func (g *launchGate) Prompt(s agentrunner.Session, text string) error {
	if err := g.wait("prompt"); err != nil {
		return err
	}
	return g.Runner.Prompt(s, text)
}

// cancelDuringLaunch queues a judge, cancels it while its launch is held at the
// call at names, then releases the launch, which fails with launchErr if set.
// beforeRelease runs just before the release.
func cancelDuringLaunch(t *testing.T, at string, launchErr error, beforeRelease func(*servertest.Harness)) (*servertest.Harness, *runnerfake.Runner, string) {
	t.Helper()
	gate := &launchGate{at: at, err: launchErr, reached: make(chan struct{}), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(gate.release) })
	h, fake, store := queueJudge(t, "claude", "2.1.328 (Claude Code)", func(f *runnerfake.Runner, c *server.Config) {
		gate.Runner = f
		servertest.WithRunner(gate)(c)
	})
	// Runs before the harness's cleanup, which waits for the launch.
	t.Cleanup(release)
	select {
	case <-gate.reached:
	case <-time.After(10 * time.Second):
		t.Fatalf("the launch never reached %s", at)
	}

	// The cancel waits for the run to settle, so the launch must go on meanwhile.
	cancelled := make(chan error, 1)
	go func() {
		ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
		defer stop()
		res, err := h.Client.Tickets.Cancel(ctx, tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}.String(), true)
		if err == nil && res.Refused {
			t.Errorf("cancel refused: %+v", res)
		}
		cancelled <- err
	}()
	waitJudgeTicket(t, store, "status: cancelled")
	if beforeRelease != nil {
		beforeRelease(h)
	}
	release()
	if err := <-cancelled; err != nil {
		t.Fatal(err)
	}
	return h, fake, store
}

// wantStillCancelled checks the end of a cancelled judge: no agent, no attempt
// logged, nothing reopened and no second start.
func wantStillCancelled(t *testing.T, h *servertest.Harness, fake *runnerfake.Runner, store string) {
	t.Helper()
	h.Server.Rescan()
	if body := readJudgeTicket(t, store); !strings.Contains(body, "status: cancelled") {
		t.Errorf("ticket = %s, want it cancelled", body)
	}
	if n := judgeAttempts(t, store); n != 0 {
		t.Errorf("%d attempts logged, want none", n)
	}
	if _, live, err := fake.Find(judgeLabel); err != nil || live {
		t.Errorf("agent live = %v, %v; want none", live, err)
	}
	if n := len(fake.StartOptions(judgeLabel)); n != 1 {
		t.Errorf("starts = %d, want 1", n)
	}
}

var launchSteps = map[string]string{"before the agent starts": "start", "before the prompt": "prompt"}

func TestJudgeCancel_DuringTheLaunchStaysCancelled(t *testing.T) {
	t.Parallel()
	for name, at := range launchSteps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, fake, store := cancelDuringLaunch(t, at, nil, nil)
			servertest.WaitFor(t, 10*time.Second, "the run to end", func() bool { return len(h.Server.Runs()) == 0 })
			wantStillCancelled(t, h, fake, store)
		})
	}
}

func TestJudgeCancel_DuringALaunchThatFailsStaysCancelled(t *testing.T) {
	t.Parallel()
	for name, at := range launchSteps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var events <-chan wire.Event
			h, fake, store := cancelDuringLaunch(t, at, errors.New("launch broke"), func(h *servertest.Harness) {
				events = rigs.EventStream(t, h)
			})
			// Published once the failure is handled: the registry entry goes earlier.
			waitEvent(t, events, wire.EventIterationLaunchFailed)
			wantStillCancelled(t, h, fake, store)
		})
	}
}

func waitEvent(t *testing.T, events <-chan wire.Event, want string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				t.Fatalf("the event stream closed before %s", want)
			}
			if ev.Type == want {
				return
			}
		case <-timeout:
			t.Fatalf("no %s event", want)
		}
	}
}

// stopHeldPrompt holds the launch prompt until the server's stop cancels it.
type stopHeldPrompt struct {
	*runnerfake.Runner
	reached chan struct{}
}

func (r *stopHeldPrompt) PromptLaunch(ctx context.Context, _ agentrunner.Session, _ string, _ func(string)) error {
	close(r.reached)
	<-ctx.Done()
	return ctx.Err()
}

func TestJudgeCancel_ThenCutOffByTheServerStopStaysCancelled(t *testing.T) {
	t.Parallel()
	held := &stopHeldPrompt{reached: make(chan struct{})}
	h, fake, store := queueJudge(t, "claude", "2.1.328", func(f *runnerfake.Runner, c *server.Config) {
		held.Runner = f
		servertest.WithRunner(held)(c)
	})
	select {
	case <-held.reached:
	case <-time.After(10 * time.Second):
		t.Fatal("the launch never reached the prompt")
	}
	// Written directly: the cancel request would hold up the stop until its own
	// wait for the run gave up.
	updateTicket(t, judgePath(store), func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled })

	// The stop waits for the launch to end.
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}

	wantStillCancelled(t, h, fake, store)
}

func TestJudgeCancel_OrPauseBeforeGxStopsTheRunLeavesTheTicket(t *testing.T) {
	t.Parallel()
	stops := map[string]func(*testing.T, *servertest.Harness){
		"process storm": stormStopJudge,
		// A budget stop reopens a claimed judge, so it shows a lost guard on the ticket.
		"budget": func(_ *testing.T, h *servertest.Harness) {
			h.Server.Budget().RecordSpend("other", 6)
			h.Server.Budget().PollBudget()
		},
	}
	states := map[string]func(*schema.Ticket){
		"paused": func(tk *schema.Ticket) {
			tk.Status, tk.PauseReason = schema.StatusPaused, schema.PauseReason(events.IterationError)
		},
		"cancelled": func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled },
	}
	for stateName, edit := range states {
		for stopName, stop := range stops {
			t.Run(stateName+", "+stopName, func(t *testing.T) {
				t.Parallel()
				h, fake, store := queueJudge(t, "claude", "2.1.328", watchedJudge, func(_ *runnerfake.Runner, c *server.Config) {
					c.BudgetHardLimit = 5
					c.BudgetKillGrace = time.Millisecond
					c.BudgetPollInterval = time.Hour
				})
				awaitJudgeRun(t, h, fake, 1)
				markJudgeReady(t, h)
				updateTicket(t, judgePath(store), edit)
				before, err := schema.ParseTicket(judgePath(store))
				if err != nil {
					t.Fatal(err)
				}

				stop(t, h)
				servertest.WaitFor(t, 10*time.Second, "the run to end", func() bool { return len(h.Server.Runs()) == 0 })
				if _, live, err := fake.Find(judgeLabel); err != nil || live {
					t.Errorf("agent live = %v, %v; want none", live, err)
				}
				// The run leaves the registry before the settle ends; the stop waits for it.
				if err := h.Stop(); err != nil {
					t.Fatal(err)
				}

				after, err := schema.ParseTicket(judgePath(store))
				if err != nil {
					t.Fatal(err)
				}
				if after.Status != before.Status || after.PauseReason != before.PauseReason {
					t.Errorf("ticket = %s %q, want %s %q", after.Status, after.PauseReason, before.Status, before.PauseReason)
				}
				if n := judgeAttempts(t, store); n != 0 {
					t.Errorf("%d attempts logged, want none", n)
				}
				if n := len(fake.StartOptions(judgeLabel)); n != 1 {
					t.Errorf("starts = %d, want 1", n)
				}
			})
		}
	}
}
