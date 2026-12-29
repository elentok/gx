package queue_test

import (
	"context"
	"github.com/elentok/gx/server/servertest/rigs"
	"testing"
	"time"

	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
)

// startsWithLive reports whether queuing first starts an iteration while live
// agents of its root already run. A start can take long on a loaded machine, so
// a test expecting one waits generously; a refusal is the absence of the event
// and can only be a bounded quiet window.
func startsWithLive(t *testing.T, h *servertest.Harness, root, first string, live int, wantStart bool) bool {
	t.Helper()
	servertest.RegisterTurn(h)
	for i := 0; i < live; i++ {
		h.Server.Registry().PutRun(root, runs.Run{Address: root + "/9" + string(rune('0'+i)), Runner: "pty"})
	}
	wait := 2 * time.Second
	if wantStart {
		wait = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	if res, err := h.Client.Queue.Add(ctx, first, "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	for ev := range evs {
		if ev.Type == wire.EventIterationStarted {
			return true
		}
	}
	return false
}

// The one-offs epic runs up to max-one-off-agents at once, whatever the
// per-root cap says; a ticket's agent field (known, unknown) does not matter
// to the cap.
// Large: the runner could cap one-offs by the per-root limit; only a live scheduler choosing whether to start shows it.
func TestRunner_OneOffsEpicUsesTheOneOffCapNotThePerRootCap(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		oneOffCap, live int
		starts          bool
	}{{3, 2, true}, {2, 2, false}} {
		store, repo := t.TempDir(), testutil.TempRepo(t)
		servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "01", "a", servertest.TicketOpts{Type: "prompt", Agent: "nonsense"})
		servertest.SetProjectRepo(t, store, "proj", repo)
		h := servertest.StartWithStore(t, store, func(c *server.Config) {
			c.MaxAgentsPerRoot = 1
			c.MaxOneOffAgents = tc.oneOffCap
			c.MaxAgents = 10
			c.PollInterval = 50 * time.Millisecond
		})
		if got := startsWithLive(t, h, "proj:one-offs", "proj:one-offs/01", tc.live, tc.starts); got != tc.starts {
			t.Errorf("max-one-off-agents %d with %d live: started = %v, want %v", tc.oneOffCap, tc.live, got, tc.starts)
		}
	}
}

// A project's own execution-queue block replaces the global per-root and one-off
// caps for that project's roots.
// Large: the runner could ignore a project's cap override; a config merge test cannot see which cap the scheduler reads.
func TestRunner_ProjectOverridesThePerEpicAndOneOffCaps(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, epic, override string
		starts               bool
	}{
		{"one-off cap lowered", queue.OneOffsEpic, `"max-one-off-agents":1`, false},
		{"per-epic cap raised", "feature", `"max-agents-per-epic":2`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, repo := t.TempDir(), testutil.TempRepo(t)
			servertest.WriteTicketWith(t, store, "proj", tc.epic, "01", "a", servertest.TicketOpts{Type: "prompt"})
			extra := `,"auto-ff-merge":true,"execution-queue":{` + tc.override + `}`
			if err := servertest.WriteProjectRepo(store, "proj", repo, extra); err != nil {
				t.Fatal(err)
			}
			h := servertest.StartWithStore(t, store, func(c *server.Config) {
				c.MaxAgentsPerRoot = 1
				c.MaxOneOffAgents = 3
				c.MaxAgents = 10
				c.PollInterval = 50 * time.Millisecond
			})
			root := "proj:" + tc.epic
			if got := startsWithLive(t, h, root, root+"/01", 1, tc.starts); got != tc.starts {
				t.Errorf("project %s with 1 live: started = %v, want %v", tc.override, got, tc.starts)
			}
		})
	}
}

// A claude one-off and a codex one-off run side by side under one cap, each
// under its own ticket's agent, whatever agent the queue items name.
func TestRunner_OneOffsRunClaudeAndCodexUnderOneCap(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "01", "a", servertest.TicketOpts{Type: "prompt", Agent: "claude"})
	servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "02", "b", servertest.TicketOpts{Type: "prompt", Agent: "codex"})
	fake := runnerfake.NewRunner()
	h := rigs.StartOneOffsHarness(t, store, servertest.WithRunner(fake))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, addr := range []string{"proj:one-offs/01", "proj:one-offs/02"} {
		if res, err := h.Client.Queue.Add(ctx, addr, "claude"); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", addr, res, err)
		}
	}
	got := rigs.WaitForAgentKinds(t, fake, "01", "02")
	if got["one-offs-iter-01"] != "claude" || got["one-offs-iter-02"] != "codex" {
		t.Errorf("agent kinds = %v, want 01 claude and 02 codex", got)
	}
}

// A one-off with no agent field, or an unknown one, launches with the agent of
// its queue item.
func TestRunner_OneOffWithoutAKnownAgentUsesTheQueueItemAgent(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "01", "a", servertest.TicketOpts{Type: "prompt"})
	servertest.WriteTicketWith(t, store, "proj", queue.OneOffsEpic, "02", "b", servertest.TicketOpts{Type: "prompt", Agent: "nonsense"})
	fake := runnerfake.NewRunner()
	h := rigs.StartOneOffsHarness(t, store, servertest.WithRunner(fake))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, addr := range []string{"proj:one-offs/01", "proj:one-offs/02"} {
		if res, err := h.Client.Queue.Add(ctx, addr, "codex"); err != nil || res.Refused {
			t.Fatalf("add %s: %+v, %v", addr, res, err)
		}
	}
	for name, kind := range rigs.WaitForAgentKinds(t, fake, "01", "02") {
		if kind != "codex" {
			t.Errorf("%s started as %q, want the queue item's codex", name, kind)
		}
	}
}

// An old single-ticket epic keeps the per-root cap; the one-off cap is for the
// one-offs epic only.
// Large: an old one-off epic could get the one-off cap and start a second agent; only a live scheduler shows it.
func TestRunner_OldOneOffEpicKeepsThePerRootCap(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicketWith(t, store, "proj", "legacy", "01", "one-off", servertest.TicketOpts{Type: "prompt"})
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) {
		c.MaxAgentsPerRoot = 1
		c.MaxOneOffAgents = 3
		c.PollInterval = 50 * time.Millisecond
	})
	if startsWithLive(t, h, "proj:legacy", "proj:legacy/01", 1, false) {
		t.Error("old one-off epic started a second agent past the per-root cap")
	}
}
