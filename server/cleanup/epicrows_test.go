package cleanup_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/epicstamp"
)

type epicRig struct{ store, repo string }

func newEpicRig(t *testing.T) epicRig {
	t.Helper()
	r := epicRig{store: t.TempDir(), repo: listRepo(t)}
	if err := servertest.WriteEpic(r.store, "proj", ""); err != nil {
		t.Fatal(err)
	}
	servertest.SetProjectRepo(t, r.store, "proj", r.repo)
	return r
}

// ticket writes epic's one ticket, last changed long ago.
func (r epicRig) ticket(t *testing.T, epic, status string) {
	t.Helper()
	servertest.WriteTicketWith(t, r.store, "proj", epic, "01", "t", servertest.TicketOpts{Status: status})
	r.age(t, epic, "01-t.md")
}

func (r epicRig) age(t *testing.T, epic, file string) {
	t.Helper()
	old, err := time.Parse(time.RFC3339, testutil.AgedDate)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(r.store, "proj", epic, "issues", file), old, old); err != nil {
		t.Fatal(err)
	}
}

func (r epicRig) start(t *testing.T) *servertest.Harness {
	t.Helper()
	if err := testutil.AgeRepo(r.repo); err != nil {
		t.Fatal(err)
	}
	return servertest.StartWithStore(t, r.store)
}

func allRows(t *testing.T, h *servertest.Harness) []ops.CleanupRow {
	t.Helper()
	list := scannedList(t, h)
	for _, p := range list.Projects {
		if p.Error != "" {
			t.Fatalf("project %s: %s", p.Project, p.Error)
		}
	}
	return list.Rows
}

func assertRows(t *testing.T, h *servertest.Harness, want map[string]string) {
	t.Helper()
	if got := rowReasons(allRows(t, h)); !maps.Equal(got, want) {
		t.Errorf("rows = %v, want %v", got, want)
	}
}

// unmergedBranch gives repo an old branch checked out in a clean worktree.
func unmergedBranch(t *testing.T, repo, branch string) string {
	t.Helper()
	oldBranch(t, repo, branch)
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, repo, "worktree", "add", wt, branch)
	return wt
}

func TestCleanupEpics_AMergedEpicIsOneSafeRowWithItsBranchesAndWorktrees(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "landed", "done")
	wt := mergedWorktree(t, r.repo, "landed")
	iter := filepath.Join(t.TempDir(), "iter")
	gitIn(t, r.repo, "worktree", "add", "-b", "ralph-loop/landed-item-01", iter, "landed")
	h := r.start(t)

	rows := allRows(t, h)
	want := map[string]string{"proj:epic:landed": "safe: Finished, work is on main"}
	if got := rowReasons(rows); !maps.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	wantParts := []ops.CleanupPart{
		{Kind: ops.CleanupKindWorktree, Name: resolved(t, wt), Ticked: true},
		{Kind: ops.CleanupKindBranch, Name: "landed", Ticked: true},
		{Kind: ops.CleanupKindWorktree, Name: resolved(t, iter), Ticked: true},
		{Kind: ops.CleanupKindBranch, Name: "ralph-loop/landed-item-01", Ticked: true},
		{Kind: ops.CleanupKindEpic, Name: "landed", Ticked: true},
	}
	if got := partsOf(rows, "proj:epic:landed"); !slices.Equal(got, wantParts) {
		t.Errorf("parts = %+v, want %+v", got, wantParts)
	}
}

func resolved(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCleanupEpics_AnUnfinishedRetroMakesTheRowUntickableYourCall(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "landed", "done")
	mergedWorktree(t, r.repo, "landed")
	servertest.WriteTicketWith(t, r.store, "proj", "one-offs", "01", "retro",
		servertest.TicketOpts{Type: "evolve", Unique: "evolve:proj/landed"})
	h := r.start(t)

	rows := allRows(t, h)
	want := map[string]string{"proj:epic:landed": "your-call: the Retro proj:one-offs/01 of landed is not finished; wait for it or cancel it"}
	if got := rowReasons(rows); !maps.Equal(got, want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	row := rows[0]
	ticked := slices.ContainsFunc(row.Parts, func(p ops.CleanupPart) bool { return p.Ticked })
	if !row.Untickable || ticked || row.RetroAddress != "proj:one-offs/01" {
		t.Errorf("row = %+v, want untickable, unticked, with the Retro's address", row)
	}
}

func TestCleanupEpics_AFinishedUnmergedEpicIsUnclear(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "unlanded", "done")
	unmergedBranch(t, r.repo, "unlanded")
	h := r.start(t)

	assertRows(t, h, map[string]string{"proj:epic:unlanded": "unclear: Finished, not merged, no pull request"})
}

func TestCleanupEpics_AnEpicThatIsNotQuietAddsNoRowAtAll(t *testing.T) {
	r := newEpicRig(t)
	servertest.WriteTicketWith(t, r.store, "proj", "fresh", "01", "t", servertest.TicketOpts{Status: "done"})
	mergedWorktree(t, r.repo, "fresh")
	h := r.start(t)

	assertRows(t, h, map[string]string{})
}

func TestCleanupEpics_AQueuedEpicAddsNoRowAtAll(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "blocker", "open")
	r.ticket(t, "queued", "open")
	servertest.WriteEpicBlockedBy(t, r.store, "proj", "queued", "blocker")
	mergedWorktree(t, r.repo, "queued")
	h := r.start(t)
	res, err := h.Client.Queue.Add(context.Background(), "proj:queued/01", "claude")
	if err != nil || res.Refused {
		t.Fatalf("queue add = %+v, err = %v", res, err)
	}
	r.ticket(t, "queued", "done")

	assertRows(t, h, map[string]string{})
}

func TestCleanupEpics_AnOpenEpicAddsNoRowWhetherPushedOrNot(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "local", "open")
	r.ticket(t, "pushed", "open")
	unmergedBranch(t, r.repo, "local")
	unmergedBranch(t, r.repo, "pushed")
	origin := t.TempDir()
	gitIn(t, origin, "init", "--bare")
	gitIn(t, r.repo, "remote", "add", "origin", origin)
	gitIn(t, r.repo, "push", "origin", "pushed")
	h := r.start(t)

	assertRows(t, h, map[string]string{})
}

func TestCleanupEpics_AnEpicWaitingForItsPullRequestAddsNoRow(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "in-review", "done")
	if err := epicstamp.StampEpicFields(filepath.Join(r.store, "proj", "in-review"), map[string]any{"pr_number": 5}); err != nil {
		t.Fatal(err)
	}
	unmergedBranch(t, r.repo, "in-review")
	h := r.start(t)

	assertRows(t, h, map[string]string{})
}

func TestCleanupEpics_AMergedIterationBranchOfAnOpenEpicIsListed(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "going", "open")
	oldBranch(t, r.repo, "going")
	gitIn(t, r.repo, "branch", "ralph-loop/going-item-01", "going")
	h := r.start(t)

	rows := allRows(t, h)
	ids := slices.Collect(maps.Keys(rowReasons(rows)))
	if want := []string{"proj:branch:ralph-loop/going-item-01"}; !slices.Equal(ids, want) {
		t.Errorf("rows = %v, want %v", ids, want)
	}
}

func TestCleanupEpics_TheStandingEpicsAreNeverRowsAndHoldNoBranchBack(t *testing.T) {
	r := newEpicRig(t)
	r.ticket(t, "one-offs", "open")
	r.ticket(t, "follow-ups", "open")
	oldBranch(t, r.repo, "ralph-loop/one-offs-item-01")
	oldBranch(t, r.repo, "follow-ups")
	h := r.start(t)

	assertRows(t, h, map[string]string{
		"proj:branch:ralph-loop/one-offs-item-01": "unclear: 1 commit only on this Mac",
		"proj:branch:follow-ups":                  "unclear: 1 commit only on this Mac",
	})
}

func TestCleanupEpics_AFinishedEpicWithNoRepoIsSafeAndArchives(t *testing.T) {
	store := t.TempDir()
	r := epicRig{store: store}
	r.ticket(t, "finished", "done")
	r.ticket(t, "going", "open")
	h := servertest.StartWithStore(t, store)
	ctx := context.Background()

	assertRows(t, h, map[string]string{"proj:epic:finished": "safe: Finished"})

	rep, err := h.Client.Reads.Cleanup(ctx, "proj")
	if err != nil || len(rep.Rows) != 1 {
		t.Errorf("one project's rows = %+v, err = %v, want the same one", rep.Rows, err)
	}
	res, err := h.Client.Reads.ArchiveCleanupEpic(ctx, archiveReq("finished"))
	if err != nil || res.Refused {
		t.Errorf("archive finished = %+v, err = %v", res, err)
	}
	res, err = h.Client.Reads.ArchiveCleanupEpic(ctx, archiveReq("going"))
	if err != nil || res.Reason != ops.ReasonCleanupNotDone {
		t.Errorf("archive going = %+v, err = %v, want %s", res, err, ops.ReasonCleanupNotDone)
	}
}
