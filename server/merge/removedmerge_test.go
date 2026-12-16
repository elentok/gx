package merge_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/testutil"
)

// removedRig is a finished epic "blocker" the Person queued and then removed.
// auto says whether automatic merge is on.
func removedRig(t *testing.T, auto bool) (h *servertest.Harness, store, repo string) {
	t.Helper()
	store, repo = t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "blocker")
	writeCompleteEpic(t, store, "blocker")
	if auto {
		servertest.SetProjectRepo(t, store, "proj", repo)
	} else {
		servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	}
	h = servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	ctx := context.Background()
	if res, err := h.Client.Queue.Add(ctx, "proj:blocker/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if res, err := h.Client.Queue.Remove(ctx, "proj:blocker/01"); err != nil || res.Refused {
		t.Fatalf("remove: %+v, %v", res, err)
	}
	return h, store, repo
}

func epicMD(t *testing.T, store string) string {
	t.Helper()
	return servertest.ReadFile(t, filepath.Join(store, "proj", "blocker", "ticket.md"))
}

func TestRemovedEpic_OnTimeFinishCompletesWithoutMerging(t *testing.T) {
	t.Parallel()
	h, store, repo := removedRig(t, true)
	before := revParse(t, repo)

	if err := h.Server.Merger().CompleteRootOf("proj:blocker/01"); err != nil {
		t.Fatal(err)
	}

	if got := revParse(t, repo); got != before {
		t.Errorf("trunk moved from %s to %s", before, got)
	}
	md := epicMD(t, store)
	if !strings.Contains(md, "completed_at:") || strings.Contains(md, "merged_at:") {
		t.Errorf("want completed_at and no merged_at:\n%s", md)
	}
}

func TestRemovedEpic_HandMergeIsStamped(t *testing.T) {
	t.Parallel()
	h, store, repo := removedRig(t, true)
	if err := h.Server.Merger().CompleteRootOf("proj:blocker/01"); err != nil {
		t.Fatal(err)
	}
	runGitIn(t, repo, "merge", "-q", "--ff-only", "blocker")

	waitFor(t, func() bool { return strings.Contains(epicMD(t, store), "merged_at:") })
}

func TestRemovedEpic_MarkAsMergedStamps(t *testing.T) {
	t.Parallel()
	h, store, _ := removedRig(t, true)
	if err := h.Server.Merger().CompleteRootOf("proj:blocker/01"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Client.Tickets.EpicMarkMerged(context.Background(), "proj:blocker"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(epicMD(t, store), "merged_at:") {
		t.Errorf("no merged_at:\n%s", epicMD(t, store))
	}
}

func TestRemovedEpic_PersonsMergeStillMerges(t *testing.T) {
	t.Parallel()
	h, store, repo := removedRig(t, true)
	before := revParse(t, repo)
	if res, err := h.Client.Tickets.EpicMerge(context.Background(), "proj:blocker"); err != nil || !res.Merged {
		t.Fatalf("merge: %+v, %v", res, err)
	}
	if revParse(t, repo) == before {
		t.Error("trunk did not move")
	}
	if !strings.Contains(epicMD(t, store), "merged_at:") {
		t.Errorf("no merged_at:\n%s", epicMD(t, store))
	}
}

func TestRemovedEpic_HandMergeOfAFirstSliceReleasesTheNext(t *testing.T) {
	t.Parallel()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	commitOnBranch(t, repo, "first")
	writeCompleteEpic(t, store, "first")
	servertest.WriteTicketWith(t, store, "proj", "second", "01", "d", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, store, "proj", "second", "first")
	rigs.WriteSlicedDesign(t, store, "proj", "first", "second")
	if err := servertest.WriteProjectRepo(store, "proj", repo, `,"landing":"on-done"`); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.PollInterval = 50 * time.Millisecond })
	launched := make(chan *servertest.Turn, 1)
	h.OnTurn(func(p *servertest.Turn) {
		commitWork(t, p, "second")
		launched <- p
	})
	ctx := context.Background()
	for _, step := range []func(context.Context, string) error{
		func(c context.Context, a string) error { _, err := h.Client.Queue.Add(c, a, "claude"); return err },
		func(c context.Context, a string) error { _, err := h.Client.Queue.Remove(c, a); return err },
	} {
		if err := step(ctx, "proj:first/01"); err != nil {
			t.Fatal(err)
		}
	}
	if res, err := h.Client.Queue.Add(ctx, "proj:second/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add second: %+v, %v", res, err)
	}
	runGitIn(t, repo, "merge", "-q", "--ff-only", "first")

	assertSecondSliceReleased(t, store, launched)
}
