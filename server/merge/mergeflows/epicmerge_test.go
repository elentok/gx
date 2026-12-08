package mergeflows_test

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

// ticketFiles is every epic's ticket.md and ticket file in the store, by path.
func ticketFiles(t *testing.T, store string) map[string]string {
	t.Helper()
	var paths []string
	for _, pattern := range []string{"*/ticket.md", "*/issues/*.md"} {
		m, err := filepath.Glob(filepath.Join(store, "proj", pattern))
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, m...)
	}
	files := map[string]string{}
	for _, p := range paths {
		files[p] = servertest.ReadFile(t, p)
	}
	return files
}

func TestStampEpic_ImplMergeCompletesMapAndFilesItsRetro(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	done := servertest.TicketOpts{Status: "done"}
	servertest.WriteTicketWith(t, f.Store, "proj", "design", "01", "t", done)
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "design"), "ticket.md", "---\nkind: map\nstatus: open\nslices:\n  - epic: design-impl\n    branch: design-impl\n---\n# Map\n")
	servertest.WriteTicketWith(t, f.Store, "proj", "design-impl", "01", "t", done)
	f.H.Server.Rescan()

	root := queue.RootRef{Project: "proj", Epic: "design-impl"}
	f.H.Server.Merger().StampEpic(root, filepath.Join(f.Store, "proj", "design-impl"), "merged_at")

	var retros []string
	servertest.Poll(10*time.Second, func() bool {
		retros, _ = filepath.Glob(filepath.Join(f.Store, "proj", tickets.OneOffsEpic, "issues", "*-evolve-design-2*.md"))
		return len(retros) > 0
	})
	if len(retros) != 1 {
		t.Fatalf("retros of the done map = %v, want one", retros)
	}
	md := servertest.ReadFile(t, filepath.Join(f.Store, "proj", "design", "ticket.md"))
	if !strings.Contains(md, "status: done") {
		t.Errorf("map not done:\n%s", md)
	}
}

func TestStampEpic_TwoSliceMapIsDoneOnlyAfterTheLastSlice(t *testing.T) {
	t.Parallel()
	f := retroFixture(t, rigs.WithEvolve(config.EvolveContributor))
	done := servertest.TicketOpts{Status: "done"}
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "two"), "ticket.md", "---\nkind: map\nstatus: open\nslices:\n  - epic: two-impl\n    branch: two-impl\n  - epic: two-part-2\n    branch: two-part-2\n---\n# Map\n")
	servertest.WriteTicketWith(t, f.Store, "proj", "two-impl", "01", "t", done)
	servertest.WriteTicketWith(t, f.Store, "proj", "two-part-2", "01", "t", done)
	f.H.Server.Rescan()
	root := queue.RootRef{Project: "proj", Epic: "two-impl"}
	retros := func() []string {
		m, _ := filepath.Glob(filepath.Join(f.Store, "proj", tickets.OneOffsEpic, "issues", "*-evolve-two-2*.md"))
		return m
	}

	f.H.Server.Merger().StampEpic(root, filepath.Join(f.Store, "proj", "two-impl"), "merged_at")
	m := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", "two"))
	if m.Status == "done" || !m.MergedAt.IsZero() {
		t.Fatalf("map after the first Slice = status %q merged_at %v, want open and none", m.Status, m.MergedAt)
	}

	f.H.Server.Merger().StampEpic(queue.RootRef{Project: "proj", Epic: "two-part-2"}, filepath.Join(f.Store, "proj", "two-part-2"), "merged_at")
	servertest.Poll(10*time.Second, func() bool { return len(retros()) > 0 })
	if got := retros(); len(got) != 1 {
		t.Fatalf("retros = %v, want one", got)
	}
	m = tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", "two"))
	last := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", "two-part-2")).MergedAt
	if m.Status != "done" || !m.MergedAt.Equal(last) {
		t.Errorf("map = status %q merged_at %v, want done at %v", m.Status, m.MergedAt, last)
	}
}

func TestEpicMerge_RefusalsWriteNothing(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {Status: "done"}}, func(*schedFixture, *servertest.Turn, string) {
		t.Error("a refused merge launched an agent")
	})
	done := servertest.TicketOpts{Status: "done"}
	servertest.WriteTicketWith(t, f.Store, "proj", "map-epic", "01", "t", done)
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "map-epic"), "ticket.md", "---\nkind: map\nstatus: open\n---\n# Map\n")
	servertest.WriteTicketWith(t, f.Store, "proj", "merged", "01", "t", done)
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "merged"), "ticket.md", "---\nstatus: done\nmerged_at: 2026-01-02T03:04:05Z\n---\n# Merged\n")
	servertest.WriteTicketWith(t, f.Store, "proj", "pending", "01", "t", done)
	servertest.WriteTicketWith(t, f.Store, "proj", "pending", "02", "merge", servertest.TicketOpts{Type: "merge"})
	servertest.WriteTicketWith(t, f.Store, "proj", "open", "01", "t", servertest.TicketOpts{})
	// The stored reason of a refused merge must survive it byte for byte.
	testutil.WriteFile(t, filepath.Join(f.Store, "proj", "open"), "ticket.md", "---\nland_block_kind: dirty-trunk\nland_block_reason: trunk dirty\n---\n# Open\n")
	servertest.WriteTicketWith(t, f.Store, "proj", queue.OneOffsEpic, "01", "t", servertest.TicketOpts{})
	for _, branch := range []string{"map-epic", "merged", "pending", "open"} {
		gitOut(t, f.Repo, "branch", branch)
	}
	f.H.Server.Rescan()
	before := ticketFiles(t, f.Store)

	for addr, want := range map[string]string{
		"proj:" + schedEpic + "/01": wire.ReasonInvalidAddress,
		"::":                        wire.ReasonInvalidAddress,
		"proj:nope":                 wire.ReasonUnknownTicket,
		"nope:" + schedEpic:         wire.ReasonUnknownTicket,
		"proj:map-epic":             wire.ReasonMapEpic,
		"proj:" + queue.OneOffsEpic: wire.ReasonOneOffsEpic,
		"proj:merged":               wire.ReasonAlreadyMerged,
		"proj:pending":              wire.ReasonMergePending,
		"proj:open":                 wire.ReasonNotComplete,
		"proj:" + schedEpic:         wire.ReasonBranchMissing,
	} {
		res, err := f.H.Client.Tickets.EpicMerge(context.Background(), addr)
		if err != nil || !res.Refused || res.Reason != want {
			t.Errorf("merge %s = %+v, %v, want refusal %s", addr, res, err, want)
		}
	}

	if q, err := f.H.Client.Queue.Items(context.Background()); err != nil || len(q) != 0 {
		t.Errorf("queue = %+v, %v, want empty", q, err)
	}
	after := ticketFiles(t, f.Store)
	for path, body := range after {
		if before[path] != body {
			t.Errorf("%s written by a refused merge:\n%s", path, body)
		}
	}
	if len(after) != len(before) {
		t.Errorf("ticket files = %d, want %d", len(after), len(before))
	}
}

func TestEpicMerge_CommitlessEpicWithNoBranchIsStampedMerged(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {Status: "done"}}, func(*schedFixture, *servertest.Turn, string) {})
	servertest.WriteTicketWith(t, f.Store, "proj", "research", "01", "t", servertest.TicketOpts{Status: "done", Type: "research"})
	f.H.Server.Rescan()

	res, err := f.H.Client.Tickets.EpicMerge(context.Background(), "proj:research")
	if err != nil || res.Refused || !res.Merged {
		t.Fatalf("merge = %+v, %v, want merged", res, err)
	}
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", "research"))
	if md.MergedAt.IsZero() {
		t.Error("epic has no merged_at")
	}
	if md.LinesAdded == nil || *md.LinesAdded != 0 || md.LinesRemoved == nil || *md.LinesRemoved != 0 {
		t.Errorf("lines = %v/%v, want 0/0", md.LinesAdded, md.LinesRemoved)
	}
	if tip := servertest.GitOut(t, f.Repo, "rev-parse", "main"); md.RangeBase != tip || md.RangeTip != tip {
		t.Errorf("range = %q..%q, want empty at %q", md.RangeBase, md.RangeTip, tip)
	}
}

// completedUnmerged runs the epic to its completion with auto-ff-merge off,
// returning the event stream.
func completedUnmerged(ctx context.Context, t *testing.T, f *schedFixture) <-chan wire.Event {
	t.Helper()
	servertest.SetProjectRepoNoAutoMerge(t, f.Store, "proj", f.Repo)
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)
	f.AssertStamps(t, false)
	if f.rootQueued(t) {
		t.Fatal("root still queued after completing with auto-ff-merge off")
	}
	return evs
}

func newFFFixture(t *testing.T) *schedFixture {
	t.Helper()
	return newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(_ *schedFixture, p *servertest.Turn, id string) {
		commitWork(t, p, id)
	})
}

func TestEpicMerge_FastForwardMergesDirectlyWithAutoFFMergeOff(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil || !res.Merged || res.Refused || res.MergeTicket != "" {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	if got := f.Git(t, "rev-parse", "main"); got != f.Git(t, "rev-parse", schedEpic) {
		t.Errorf("main at %s, want the feature branch tip", got)
	}
	f.AssertStamps(t, true)
	if f.rootQueued(t) {
		t.Error("root queued after the direct merge")
	}
	if files := f.mergeTicketFiles(t); len(files) != 0 {
		t.Errorf("merge tickets = %v, want none", files)
	}
}

func TestEpicMerge_RemovesLeftoverIterationWorktrees(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	wt := keepWorktree(t, f.Repo, schedEpic, "01")

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	f.settle(t)
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Errorf("leftover worktree still there: %v", err)
	}
}

// Another epic's iteration worktree may hold a running agent: only the merged
// epic's leftovers go.
func TestEpicMerge_KeepsAnotherEpicsIterationWorktree(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	servertest.WriteTicket(t, f.Store, "proj", "other-epic", "01", "t", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	mine := keepWorktree(t, f.Repo, schedEpic, "01")
	other := keepWorktree(t, f.Repo, "other-epic", "01")

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v", res, err)
	}
	f.settle(t)
	if _, err := os.Stat(mine); !os.IsNotExist(err) {
		t.Errorf("merged epic's leftover worktree still there: %v", err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Errorf("another epic's worktree was removed: %v", err)
	}
}

func TestEpicMerge_StampsLinesAddedAndRemovedFromTrunkBeforeToAfter(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(_ *schedFixture, p *servertest.Turn, _ string) {
		// README.md is one line on trunk: this adds three and removes one.
		testutil.WriteFile(t, p.Cwd, "README.md", "a\nb\nc\n")
		testutil.CommitAll(t, p.Cwd, "rewrite readme")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if md.LinesAdded == nil || *md.LinesAdded != 3 || md.LinesRemoved == nil || *md.LinesRemoved != 1 {
		t.Errorf("lines = %v/%v, want 3/1", md.LinesAdded, md.LinesRemoved)
	}
}

func TestEpicMerge_StampsRangeFromTrunkTipBeforeToAfter(t *testing.T) {
	t.Parallel()
	f := newSchedFixture(t, map[string]servertest.TicketOpts{"01": {}}, func(_ *schedFixture, p *servertest.Turn, _ string) {
		testutil.WriteFile(t, p.Cwd, "README.md", "a\nb\nc\n")
		testutil.CommitAll(t, p.Cwd, "rewrite readme")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	before := strings.TrimSpace(f.Git(t, "rev-parse", "main"))

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	after := strings.TrimSpace(f.Git(t, "rev-parse", "main"))
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if md.MergedAt.IsZero() || md.RangeBase != before || md.RangeTip != after || before == after {
		t.Errorf("merged_at %v range %s..%s, want %s..%s", md.MergedAt, md.RangeBase, md.RangeTip, before, after)
	}
	raw := f.EpicMD(t)
	if !strings.Contains(raw, "range_base: "+before) || !strings.Contains(raw, "range_tip: "+after) {
		t.Errorf("ticket.md lacks the range keys:\n%s", raw)
	}
}

// stampTicket rewrites the epic's ticket 01 once the server's own friction
// stamp, which lands just after the done event, is on it.
func stampTicket(t *testing.T, f *schedFixture, mutate func(*schema.Ticket)) {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(f.Store, "proj", schedEpic, "issues", "01-*.md"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("ticket 01 files = %v, %v", paths, err)
	}
	servertest.WaitFor(t, 5*time.Second, "ticket 01's friction stamp", func() bool {
		tk, err := schema.ParseTicket(paths[0])
		if err != nil {
			t.Fatal(err)
		}
		return tk.Friction != nil
	})
	if err := schema.UpdateTicket(paths[0], mutate); err != nil {
		t.Fatal(err)
	}
}

func TestEpicMerge_StampsSummedTotalsWhenEveryDoneTicketIsStamped(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	tokens := int64(1200)
	stampTicket(t, f, func(tk *schema.Ticket) {
		tk.TotalTokens, tk.ActualCost, tk.HadCodex = &tokens, 1.5, true
		tk.Friction = &schema.FrictionSummary{TotalPausedSecs: 30}
	})

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if md.TotalTokens == nil || *md.TotalTokens != 1200 || md.ActualCost != 1.5 || !md.HadCodex {
		t.Errorf("tokens/cost/codex = %v/%v/%v, want 1200/1.5/true", md.TotalTokens, md.ActualCost, md.HadCodex)
	}
	if md.Friction == nil || md.Friction.TotalPausedSecs != 30 {
		t.Errorf("friction = %+v, want 30 paused secs", md.Friction)
	}
}

func TestEpicMerge_FrictionIncludesACancelledTicket(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	tokens := int64(1200)
	stampTicket(t, f, func(tk *schema.Ticket) {
		tk.TotalTokens = &tokens
		tk.Friction = &schema.FrictionSummary{TotalPausedSecs: 30}
	})
	gone := "---\nid: \"99\"\nstatus: cancelled\ntype: implement\nfriction:\n  total_paused_secs: 12\n---\nBody.\n"
	if err := os.WriteFile(filepath.Join(f.Store, "proj", schedEpic, "issues", "99-gone.md"), []byte(gone), 0o644); err != nil {
		t.Fatal(err)
	}

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if md.Friction == nil || md.Friction.TotalPausedSecs != 42 {
		t.Errorf("friction = %+v, want 42 paused secs", md.Friction)
	}
	if md.TotalTokens == nil || *md.TotalTokens != 1200 {
		t.Errorf("tokens = %v, want 1200", md.TotalTokens)
	}
}

func TestEpicMerge_UnstampedDoneTicketLeavesTokensAndCostOffButKeepsFriction(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	stampTicket(t, f, func(tk *schema.Ticket) {
		tk.TotalTokens, tk.ActualCost = nil, 0
		tk.Friction = &schema.FrictionSummary{TotalPausedSecs: 30}
	})

	if res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	md := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic))
	if md.TotalTokens != nil || md.ActualCost != 0 {
		t.Errorf("tokens/cost = %v/%v, want unstamped", md.TotalTokens, md.ActualCost)
	}
	if md.Friction == nil || md.Friction.TotalPausedSecs != 30 {
		t.Errorf("friction = %+v, want 30 paused secs", md.Friction)
	}
}

func TestEpicMerge_RecreatesARemovedFeatureWorktree(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	wt := f.featureWorktree(t)
	if _, err := os.Stat(wt); err != nil {
		t.Fatalf("no feature worktree to remove: %v", err)
	}
	f.Git(t, "worktree", "remove", "--force", wt)
	// The merge's background removal would delete the recreated worktree.
	holdWorktreeLock(t)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil || !res.Merged {
		t.Fatalf("merge = %+v, %v, want a direct merge", res, err)
	}
	if got := gitOut(t, wt, "branch", "--show-current"); got != schedEpic {
		t.Errorf("recreated worktree on branch %q, want %q", got, schedEpic)
	}
}

func TestEpicMerge_DirtyTrunkPausesTheRootAndLeavesItQueued(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f)
	// An untracked file in main's checkout that the merge would overwrite.
	testutil.WriteFile(t, f.Repo, "01.txt", "local")

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	assertMergePaused(t, res, events.DirtyTrunk)
	if !strings.Contains(res.Message, "01.txt") {
		t.Errorf("message = %q, want the blocking file", res.Message)
	}
	ev := servertest.WaitForEvent(ctx, t, evs, wire.EventRootPaused, "proj:"+schedEpic)
	if ev.Kind != string(events.DirtyTrunk) {
		t.Errorf("kind = %q, want %q (%s)", ev.Kind, events.DirtyTrunk, ev.Message)
	}
	f.AssertRootQueued(t)
	f.AssertStamps(t, false)
}

// The root a merge re-queues pins no harness: its item has an empty agent, so
// the merge's code-review, verify and evolve tickets follow the Default harness.
func TestEpicMerge_RequeuedRootHasNoAgent(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	root := "proj:" + schedEpic + "/01"
	testutil.WriteFile(t, f.Repo, "01.txt", "local")
	if _, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic); err != nil {
		t.Fatal(err)
	}
	q, err := f.H.Client.Queue.Items(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range q {
		if it.Address == root {
			if it.Agent != "" {
				t.Errorf("re-queued root agent = %q, want empty", it.Agent)
			}
			return
		}
	}
	t.Errorf("root %s was not re-queued: %+v", root, q)
}

func TestEpicMerge_MergeErrorReturnsAMergeErrorPause(t *testing.T) {
	t.Parallel()
	f := newFFFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f)
	// A stale index lock fails the merge without any local change.
	testutil.WriteFile(t, filepath.Join(f.Repo, ".git"), "index.lock", "")

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	assertMergePaused(t, res, events.MergeError)
	if !strings.HasPrefix(res.Message, "merge failed: ") {
		t.Errorf("message = %q, want a merge failure", res.Message)
	}
	f.AssertRootQueued(t)
	f.AssertStamps(t, false)
}

// assertMergePaused checks the merge returned a pause of kind with a message.
func assertMergePaused(t *testing.T, res wire.QueueResult, kind events.Kind) {
	t.Helper()
	if !res.Paused || res.Merged || res.Refused || res.MergeTicket != "" || res.PauseKind != string(kind) || res.Message == "" {
		t.Errorf("merge = %+v, want a %s pause with a message", res, kind)
	}
}

// raceTrunk makes the completed epic fast-forward, then moves main inside the
// merge, after the merge's ancestry check.
func raceTrunk(t *testing.T, f *forkFixture) {
	t.Helper()
	gitOut(t, f.featureWorktree(t), "rebase", "-q", "main")
	var merges atomic.Int32
	f.H.Server.Merger().SetMergeInto(func(repo git.Repo, wts []git.Worktree, branch, target string) (history.MergeOutcome, error) {
		if merges.Add(1) == 1 {
			moveMain(t, f.Repo, "race")
		}
		return history.MergeBranchInto(repo, wts, branch, target)
	})
}

func TestEpicMerge_TrunkMovingDuringTheMergeForksANormalTicket(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f.schedFixture)
	raceTrunk(t, f)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil || res.Refused || res.Merged || res.Paused || res.MergeTicket != "proj:"+schedEpic+"/02" {
		t.Fatalf("merge = %+v, %v, want merge ticket 02", res, err)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "02")); strings.Contains(body, "manual:") {
		t.Errorf("race-forked ticket is manual:\n%s", body)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)
}

func TestEpicMerge_TrunkMovingDuringTheMergeAtTheCapPauses(t *testing.T) {
	t.Parallel()
	f := newForkFixtureWith(t, atMergeCap(map[string]servertest.TicketOpts{"01": {}}), nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f.schedFixture)
	raceTrunk(t, f)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	assertMergePaused(t, res, events.NeedsRebase)
	if files := f.mergeTicketFiles(t); len(files) != 0 {
		t.Errorf("forked merge tickets = %v, want none past the cap", files)
	}
	f.AssertRootQueued(t)
}

// newSquashFixture is an epic of two work tickets, since a squash needs two
// commits, plus extra's tickets. merging is the merge agent's turn.
func newSquashFixture(t *testing.T, extra map[string]servertest.TicketOpts, merging func(f *schedFixture, p *servertest.Turn)) *schedFixture {
	t.Helper()
	opts := map[string]servertest.TicketOpts{"01": {}, "02": {}}
	maps.Copy(opts, extra)
	return newSchedFixture(t, opts, func(f *schedFixture, p *servertest.Turn, id string) {
		if isMergeTurn(p) {
			merging(f, p)
			return
		}
		commitWork(t, p, id)
	})
}

// assertAheadOfMain checks how many commits the branch in the turn's directory has.
func assertAheadOfMain(t *testing.T, p *servertest.Turn, want string) {
	t.Helper()
	if got := gitOut(t, p.Cwd, "rev-list", "--count", "main..HEAD"); got != want {
		t.Errorf("commits on the branch in the merge turn = %s, want %s", got, want)
	}
}

func TestEpicMerge_ManualMergeOfAnEpicBehindTrunkGivesTheAgentOneCommit(t *testing.T) {
	t.Parallel()
	var turns atomic.Int32
	f := newSquashFixture(t, nil, func(f *schedFixture, p *servertest.Turn) {
		turns.Add(1)
		assertAheadOfMain(t, p, "1")
		rebaseAndFinish(t, f.Store, p)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f)
	moveMain(t, f.Repo, "after")

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "03")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := turns.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
}

func TestEpicMerge_AMergeTicketAPersonAddedGivesItsAgentOneCommit(t *testing.T) {
	t.Parallel()
	var turns atomic.Int32
	extra := map[string]servertest.TicketOpts{"03": {Type: "merge", BlockedBy: []string{"01", "02"}}}
	f := newSquashFixture(t, extra, func(f *schedFixture, p *servertest.Turn) {
		turns.Add(1)
		assertAheadOfMain(t, p, "1")
		rebaseAndFinish(t, f.Store, p)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := turns.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
}

func TestEpicMerge_AMergeTicketLaunchedDuringARebaseSquashesNothing(t *testing.T) {
	t.Parallel()
	var turns atomic.Int32
	var tip string
	f := newSquashFixture(t, nil, func(f *schedFixture, p *servertest.Turn) {
		turns.Add(1)
		if got := gitOut(t, p.Cwd, "rev-parse", schedEpic); got != tip {
			t.Errorf("branch moved under the rebase: %s, want %s", got, tip)
		}
		if got := gitOut(t, p.Cwd, "for-each-ref", "refs/gx/squashed/"); got != "" {
			t.Errorf("squashed refs = %s, want none", got)
		}
		gitOut(t, p.Cwd, "rebase", "--abort")
		gitOut(t, p.Cwd, "rebase", "-q", "-Xtheirs", "main")
		reportIteration(t, f.TicketFile(t, "03"), "finished")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f)
	testutil.WriteFile(t, f.Repo, "01.txt", "main")
	testutil.CommitAll(t, f.Repo, "main takes 01.txt")
	tip = strings.TrimSpace(f.Git(t, "rev-parse", schedEpic))
	wt := f.FeatureWorktree(t)
	if out, err := exec.Command("git", "-C", wt, "rebase", "main").CombinedOutput(); err == nil {
		t.Fatalf("rebase did not conflict:\n%s", out)
	}
	if busy, err := history.RebaseInProgress(wt); err != nil || !busy {
		t.Fatalf("rebase in progress = %v, %v", busy, err)
	}

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "03")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := turns.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
}

// assertManualTicket checks the merge returned the one manual merge ticket.
func (f *schedFixture) assertManualTicket(t *testing.T, res wire.QueueResult, wantID string) {
	t.Helper()
	if res.Refused || res.Merged || res.MergeTicket != "proj:"+schedEpic+"/"+wantID {
		t.Fatalf("merge = %+v, want merge ticket %s", res, wantID)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, wantID)); !strings.Contains(body, "manual: true") || !strings.Contains(body, "type: merge") {
		t.Errorf("ticket %s is not a manual merge ticket:\n%s", wantID, body)
	}
}

func TestEpicMerge_NonFFForksAManualTicketWhoseFinishMergesTheEpic(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, func(f *forkFixture, _ int) {
		if !f.rootQueued(t) {
			t.Error("root not re-queued while the manual ticket runs")
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f.schedFixture)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "02")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := f.merges.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
	if got := f.Git(t, "rev-parse", "main"); got != f.Git(t, "rev-parse", schedEpic) {
		t.Errorf("main at %s, want the rebased feature branch tip", got)
	}
	f.AssertStamps(t, true)
	if f.rootQueued(t) {
		t.Error("root still queued after the merge")
	}
}

func TestEpicMerge_ForkingAManualTicketClearsTheStoredBlock(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	completedUnmerged(ctx, t, f.schedFixture)
	block := map[string]any{"land_block_kind": "dirty-trunk", "land_block_reason": "trunk dirty"}
	if err := epicstamp.StampEpicFields(filepath.Join(f.Store, "proj", schedEpic), block); err != nil {
		t.Fatal(err)
	}

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "02")
	if md := f.EpicMD(t); strings.Contains(md, "land_block") {
		t.Errorf("fork left the block on the epic:\n%s", md)
	}
}

func TestEpicMerge_RetryTicketFinishingLastAfterTheManualOneStillMerges(t *testing.T) {
	t.Parallel()
	f := newForkFixture(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := completedUnmerged(ctx, t, f.schedFixture)
	// Trunk moves once more before the manual ticket's merge, so a retry follows it.
	var merges atomic.Int32
	f.H.Server.Merger().SetMergeInto(func(repo git.Repo, wts []git.Worktree, branch, target string) (history.MergeOutcome, error) {
		if merges.Add(1) == 1 {
			moveMain(t, f.Repo, "manual-merge")
		}
		return history.MergeBranchInto(repo, wts, branch, target)
	})

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "02")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := f.merges.Load(); got != 2 {
		t.Errorf("merge turns = %d, want 2", got)
	}
	if body := servertest.ReadFile(t, f.TicketFile(t, "03")); strings.Contains(body, "manual:") {
		t.Errorf("retry ticket is manual:\n%s", body)
	}
	if got := f.Git(t, "rev-parse", "main"); got != f.Git(t, "rev-parse", schedEpic) {
		t.Errorf("main at %s, want the rebased feature branch tip", got)
	}
	f.AssertStamps(t, true)
}

func TestEpicMerge_ManualTicketResetsTheCapAndResumesTheRoot(t *testing.T) {
	t.Parallel()
	f := newForkFixtureWith(t, atMergeCap(map[string]servertest.TicketOpts{"01": {}}), nil)
	ev := f.PauseRoot(t)
	if ev.Kind != string(events.NeedsRebase) {
		t.Fatalf("pause kind = %q (%s), want a needs-rebase pause", ev.Kind, ev.Message)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.Subscribe(ctx, t)

	res, err := f.H.Client.Tickets.EpicMerge(ctx, "proj:"+schedEpic)
	if err != nil {
		t.Fatal(err)
	}
	f.assertManualTicket(t, res, "05")
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := f.merges.Load(); got != 1 {
		t.Errorf("merge turns = %d, want 1", got)
	}
	if got := f.Git(t, "rev-parse", "main"); got != f.Git(t, "rev-parse", schedEpic) {
		t.Errorf("main at %s, want the rebased feature branch tip", got)
	}
	f.AssertStamps(t, true)
	if f.rootQueued(t) {
		t.Error("root still queued after the merge")
	}
	if got := len(f.mergeTicketFiles(t)); got != 1 {
		t.Errorf("forked merge tickets = %d, want only the manual one", got)
	}
}
