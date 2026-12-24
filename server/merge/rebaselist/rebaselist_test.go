package rebaselist

import (
	"reflect"
	"testing"

	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/wire/rebaseprogress"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

func TestPreview_ListsMovingTicketsNamesRunningOnesAndReadsTheRemoteLive(t *testing.T) {
	t.Parallel()
	// 04 is done and waits to merge; 05 never started.
	fx, wtDir := testutil.NewRebasePreviewRepo(t, "epic-a"), t.TempDir()
	for _, id := range []string{"01", "02", "03", "04"} {
		_, branch, wt := worktree.IterationIdentity("epic-a", id, wtDir)
		fx.AddWorktree(t, branch, wt)
	}
	epic := tickets.Epic{Name: "epic-a", Tickets: []tickets.Ticket{
		{Identifier: "01", Title: "first", Status: "claimed"},
		{Identifier: "02", Title: "second", Status: "claimed"},
		{Identifier: "03", Title: "third", Status: "open"},
		{Identifier: "04", Title: "fourth", Status: "done"},
		{Identifier: "05", Title: "fifth", Status: "open"},
		{Identifier: "06", Title: "sixth", Status: "claimed"},
	}, PRURL: "https://x/pr/7"}
	src := Source{
		Root: queue.RootRef{Project: "proj", Epic: "epic-a"}, Repo: fx.Repo, WorktreeDir: wtDir,
		Epics: []tickets.Epic{epic}, Epic: epic,
	}
	run := func(address string, settling bool) runs.TrackedRun {
		return runs.TrackedRun{Run: runs.Run{Address: address}, Root: "proj:epic-a", Settling: settling}
	}
	running := []runs.TrackedRun{
		run("proj:epic-a/01", false), run("proj:epic-a/02", false), run("proj:epic-a/03", true),
		{Run: runs.Run{Address: "proj:epic-b/05"}, Root: "proj:epic-b"},
		// 05 and 06 have no worktree of their own, as a ci-fix agent.
		run("proj:epic-a/05", false), run("proj:epic-a/06", true),
	}

	got, err := Preview(src, running)
	if err != nil {
		t.Fatal(err)
	}
	want := &rebaseprogress.RebasePreview{RemoteBranch: true, Tickets: []rebaseprogress.RebaseTicket{
		{ID: "01", Title: "first", Running: true},
		{ID: "02", Title: "second", Running: true},
		{ID: "03", Title: "third"},
	}, Agents: []rebaseprogress.RebaseAgent{{ID: "05", Title: "fifth"}}, PRURL: "https://x/pr/7"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("preview = %+v, want %+v", got, want)
	}

	fx.DeleteOnOrigin(t)
	assertNoRemoteBranch(t, src, "deleted on the remote")

	fx.RemoveOrigin(t)
	assertNoRemoteBranch(t, src, "no origin")
}

func assertNoRemoteBranch(t *testing.T, src Source, when string) {
	t.Helper()
	got, err := Preview(src, nil)
	if err != nil {
		t.Fatalf("%s: %v", when, err)
	}
	if got.RemoteBranch {
		t.Errorf("%s: the preview still reports a remote branch", when)
	}
}
