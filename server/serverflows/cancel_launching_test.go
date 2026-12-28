package serverflows_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

// heldLaunch is a runner that holds a launch, before the agent starts, until
// release is closed.
type heldLaunch struct {
	*servertest.TurnRunner
	held    chan struct{}
	release chan struct{}
	once    sync.Once
}

func (r *heldLaunch) Start(opts agentrunner.StartOptions) (agentrunner.Session, error) {
	r.once.Do(func() { close(r.held) })
	<-r.release
	return r.TurnRunner.Start(opts)
}

// startHeld launches proj:epic-a/01 and returns once its launch is held.
func startHeld(t *testing.T) (*servertest.Harness, *heldLaunch, string, func()) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	turn := servertest.NewTurnRunner(func(_, _ string) {})
	turn.PromptState = agentrunner.StateWorking
	r := &heldLaunch{TurnRunner: turn, held: make(chan struct{}), release: make(chan struct{})}
	release := sync.OnceFunc(func() { close(r.release) })
	h := servertest.StartWithStore(t, store, servertest.WithRunner(r))
	// After the harness, so it runs before the server stop waits for the launch.
	t.Cleanup(release)
	if res, err := h.Client.Queue.Add(context.Background(), "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	select {
	case <-r.held:
	case <-time.After(30 * time.Second):
		t.Fatal("the launch never reached the hold")
	}
	return h, r, store + "/proj/epic-a/issues/01-first.md", release
}

func TestCancel_ALaunchingTicketRefusesWithoutStop(t *testing.T) {
	t.Parallel()
	h, _, path, release := startHeld(t)

	res, err := h.Client.Tickets.Cancel(context.Background(), "proj:epic-a/01", false)
	if err != nil || !res.Refused || res.Reason != wire.ReasonTicketLive {
		t.Errorf("cancel = %+v, %v; want %s refusal", res, err, wire.ReasonTicketLive)
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "status: "+string(schema.StatusClaimed)) {
		t.Errorf("a refused cancel changed the ticket:\n%s", data)
	}
	release()
}

func TestCancel_StopEndsALaunch(t *testing.T) {
	t.Parallel()
	h, r, path, release := startHeld(t)

	cancelled := make(chan error, 1)
	go func() {
		res, err := h.Client.Tickets.Cancel(context.Background(), "proj:epic-a/01", true)
		if err == nil && res.Refused {
			t.Errorf("cancel --stop = %+v", res)
		}
		cancelled <- err
	}()
	servertest.WaitStatus(t, path, schema.StatusCancelled)
	release()
	if err := <-cancelled; err != nil {
		t.Fatalf("cancel --stop: %v", err)
	}
	h.AwaitLaunched(t, 0)

	if _, ok, _ := r.Find(servertest.HolderLabel); ok {
		t.Error("the agent is still live")
	}
	if data, _ := os.ReadFile(path); !strings.Contains(string(data), "status: "+string(schema.StatusCancelled)) {
		t.Errorf("ticket not cancelled after the launch ended:\n%s", data)
	}
}
