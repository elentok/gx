package judgetest_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
)

// launchGate is a runner that keeps a launch from returning: its first Start or
// Prompt, as at names, waits for release.
type launchGate struct {
	*runnerfake.Runner
	at               string
	once             sync.Once
	reached, release chan struct{}
}

func (g *launchGate) wait(call string) {
	if call != g.at {
		return
	}
	g.once.Do(func() {
		close(g.reached)
		<-g.release
	})
}

func (g *launchGate) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	g.wait("start")
	return g.Runner.Start(opts)
}

func (g *launchGate) Prompt(s agentrunner.Session, text string) error {
	g.wait("prompt")
	return g.Runner.Prompt(s, text)
}

func TestJudgeCancel_DuringTheLaunchStaysCancelled(t *testing.T) {
	t.Parallel()
	for name, at := range map[string]string{"before the agent starts": "start", "before the prompt": "prompt"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gate := &launchGate{at: at, reached: make(chan struct{}), release: make(chan struct{})}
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
			release()
			if err := <-cancelled; err != nil {
				t.Fatal(err)
			}
			servertest.WaitFor(t, 10*time.Second, "the run to end", func() bool { return len(h.Server.Runs()) == 0 })

			h.Server.Rescan()
			if body := readJudgeTicket(t, store); !strings.Contains(body, "status: cancelled") {
				t.Errorf("ticket = %s, want it cancelled", body)
			}
			if _, live, err := fake.Find(judgeLabel); err != nil || live {
				t.Errorf("agent live = %v, %v; want none", live, err)
			}
			if n := len(fake.StartOptions(judgeLabel)); n != 1 {
				t.Errorf("starts = %d, want 1", n)
			}
		})
	}
}
