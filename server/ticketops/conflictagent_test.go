package ticketops_test

import (
	"context"
	"github.com/elentok/gx/server/servertest/rigs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
)

var (
	writeProjectAgents = rigs.WriteProjectAgents
	hasFlag            = rigs.HasFlag
)

// runToConflict launches proj:epic-a/01 whose commit conflicts with the feature
// tip, calls midRun during the agent's turn, and returns the iteration's and the
// conflict agent's launch args.
func runToConflict(t *testing.T, agents string, midRun func(h *servertest.Harness, store, repo string)) (iter, conflict []string) {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	writeProjectAgents(t, store, repo, agents)
	var h *servertest.Harness
	fake := newTurnRunner(func(label, cwd string) {
		if strings.HasPrefix(label, "conflict-") {
			return
		}
		testutil.WriteFile(t, cwd, "agent.txt", "mine")
		testutil.CommitAll(t, cwd, "work")
		feature := filepath.Join(filepath.Dir(cwd), "epic-a")
		testutil.WriteFile(t, feature, "agent.txt", "theirs")
		testutil.CommitAll(t, feature, "conflicting")
		midRun(h, store, repo)
	})
	h = servertest.StartWithStore(t, store, servertest.WithRunner(fake))
	if res, err := h.Client.Queue.Add(context.Background(), "proj:epic-a/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	ticketPath := filepath.Join(store, "proj", "epic-a", "issues", "01-first.md")
	var label string
	servertest.WaitFor(t, 20*time.Second, "a conflict agent to start", func() bool {
		var ok bool
		label, ok = fake.Started("conflict-")
		return ok
	})
	// Let the merge settle before teardown.
	servertest.Poll(20*time.Second, func() bool {
		tk, err := schema.ParseTicket(ticketPath)
		return err == nil && tk.Status != schema.StatusClaimed
	})
	iterLabel, _ := fake.Started("epic-a-iter-")
	return fake.Args(iterLabel), fake.Args(label)
}

// A removal admits no new claim, but a merge conflict still starts its resolver.
func TestConflictAgent_StartsAfterTheEpicIsRemoved(t *testing.T) {
	t.Parallel()
	_, conflict := runToConflict(t, "", func(h *servertest.Harness, _, _ string) {
		if res, err := h.Client.Queue.Remove(context.Background(), "proj:epic-a"); err != nil || res.Refused {
			t.Errorf("remove: %+v, %v", res, err)
		}
	})
	if len(conflict) == 0 {
		t.Error("no conflict agent args recorded")
	}
}

// Large: the conflict agent could launch with the project's changed model and effort instead of the parent run's; only a
// real merge conflict launches it with real args.
func TestConflictAgent_InheritsTheParentRunsModelAndEffort(t *testing.T) {
	t.Parallel()
	iter, conflict := runToConflict(t, `,"agents":{"claude":{"model":"opus","effort":"high"}}`, func(_ *servertest.Harness, store, repo string) {
		writeProjectAgents(t, store, repo, `,"agents":{"claude":{"model":"haiku","effort":"low"}}`)
	})
	for name, args := range map[string][]string{"iteration": iter, "conflict agent": conflict} {
		if !hasFlag(args, "--model", "opus") || !hasFlag(args, "--effort", "high") {
			t.Errorf("%s args = %q, want --model opus --effort high", name, args)
		}
	}
}
