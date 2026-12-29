package cleanup_test

import (
	"context"
	"maps"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

func archiveReq(epic string) ops.CleanupWriteRequest {
	return ops.CleanupWriteRequest{Project: "proj", Epic: epic}
}

func TestCleanupArchive_DoneMergedEpicLeavesTheActiveList(t *testing.T) {
	repo, store := testutil.TempRepo(t), t.TempDir()
	servertest.WriteCompleteEpic(t, store, "landed")
	servertest.SetProjectRepo(t, store, "proj", repo)
	if err := epicstamp.StampEpicFields(filepath.Join(store, "proj", "landed"), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	h := servertest.StartWithStore(t, store)

	res, err := h.Client.Reads.ArchiveCleanupEpic(context.Background(), archiveReq("landed"))
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	archived, err := tickets.ArchivedEpicNames(filepath.Join(store, "proj"))
	if err != nil || !archived["landed"] {
		t.Errorf("archived = %v, err = %v", archived, err)
	}
	active, err := tickets.Load(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range active {
		if e.Name == "landed" {
			t.Errorf("epic still in the active list")
		}
	}
}

func TestCleanupArchive_ArchivesAFinishedEpicOfAProjectWithNoRepo(t *testing.T) {
	store := t.TempDir()
	servertest.WriteCompleteEpic(t, store, "finished")
	h := servertest.StartWithStore(t, store)

	res, err := h.Client.Reads.ArchiveCleanupEpic(context.Background(), archiveReq("finished"))
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if archived, _ := tickets.ArchivedEpicNames(filepath.Join(store, "proj")); !archived["finished"] {
		t.Errorf("epic not archived")
	}
}

func TestCleanupArchive_ArchivesADoneEpicThatHasNotLanded(t *testing.T) {
	repo, store := testutil.TempRepo(t), t.TempDir()
	servertest.WriteCompleteEpic(t, store, "unlanded")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)

	res, err := h.Client.Reads.ArchiveCleanupEpic(context.Background(), archiveReq("unlanded"))
	if err != nil || res.Refused {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if archived, _ := tickets.ArchivedEpicNames(filepath.Join(store, "proj")); !archived["unlanded"] {
		t.Errorf("unmerged epic not archived")
	}
}

func TestCleanupReport_AnUnfinishedRetroTakesTheArchiveActionAway(t *testing.T) {
	repo, store := testutil.TempRepo(t), t.TempDir()
	for _, epic := range []string{"landed", "unlanded", "free"} {
		servertest.WriteCompleteEpic(t, store, epic)
	}
	for _, epic := range []string{"landed", "free"} {
		if err := epicstamp.StampEpicFields(filepath.Join(store, "proj", epic), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store)
	for id, epic := range map[string]string{"01": "landed", "02": "unlanded"} {
		servertest.WriteTicketWith(t, store, "proj", "one-offs", id, "retro",
			servertest.TicketOpts{Type: "evolve", Unique: "evolve:proj/" + epic})
	}
	ctx := context.Background()

	rep, err := h.Client.Reads.Cleanup(ctx, "proj")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ops.CleanupEpic{}
	for _, e := range rep.Epics {
		got[e.Name] = e
	}
	for name, want := range map[string]struct{ action, refusal, retro string }{
		"landed": {ops.CleanupActionRetroBlocked, "the Retro proj:one-offs/01 of landed is not finished; wait for it or cancel it", "proj:one-offs/01"},
		"unlanded": {
			ops.CleanupActionAgent,
			"the Retro proj:one-offs/02 of unlanded is not finished; wait for it or cancel it",
			"proj:one-offs/02",
		},
		"free": {ops.CleanupActionArchive, "", ""},
	} {
		if e := got[name]; e.Action != want.action || e.ArchiveRefusal != want.refusal || e.RetroAddress != want.retro {
			t.Errorf("%s = %+v, want %+v", name, e, want)
		}
	}

	res, err := h.Client.Reads.ArchiveCleanupEpic(ctx, archiveReq("landed"))
	if err != nil || !res.Refused || res.Reason != wire.ReasonArchiveRetroUnfinished {
		t.Fatalf("archive = %+v, err = %v, want refused retro-unfinished", res, err)
	}
}

// unmergedEpic is a finished epic with a commit that only its worktree's branch
// holds, on a server with a web page.
func unmergedEpic(t *testing.T, opts ...func(*server.Config)) (r epicRig, web cleanRig, wt string) {
	t.Helper()
	r = newEpicRig(t)
	r.ticket(t, "pending", "done")
	wt = mergedWorktree(t, r.repo, "pending")
	commitFile(t, wt, "unmerged.txt")
	testutil.AmendAged(t, wt)
	if err := testutil.AgeRepo(r.repo); err != nil {
		t.Fatal(err)
	}
	opts = append(opts, servertest.WithTestHolder(), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	h := servertest.StartWithStore(t, r.store, opts...)
	hs, err := h.Client.Handshake(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return r, cleanRig{h: h, base: servertest.WebBase(hs.WebURL), cookie: servertest.Login(t, h.StateDir, hs.WebURL)}, wt
}

func TestCleanupClean_ArchivesAHandTickedUnmergedEpicAndRemovesItsParts(t *testing.T) {
	r, web, wt := unmergedEpic(t)
	req := web.shown(t, "proj:epic:pending")
	if got := web.lost(t, req); got["pending branch"] != "1 commit" {
		t.Errorf("lost = %v, want the branch's commit", got)
	}

	job := web.clean(t, req)

	if job.Removed != 1 || len(job.Stayed) != 0 {
		t.Errorf("job = %+v, want the row removed", job)
	}
	if !archivedEpic(t, r.store, "pending") || exists(wt) || gitIn(t, r.repo, "branch", "--list", "pending") != "" {
		t.Error("the epic is not archived, or its worktree or branch is left")
	}
}

func TestCleanupClean_AQueuedUnmergedEpicStaysWhole(t *testing.T) {
	r, web, wt := unmergedEpic(t, func(c *server.Config) { c.BudgetSoftLimit = 5 })
	servertest.RegisterTurn(web.h)
	web.h.Server.Budget().RecordSpend("spent", 6) // holds the launch, so the root stays queued
	req := web.shown(t, "proj:epic:pending")
	servertest.WriteTicket(t, r.store, "proj", "pending", "02", "more", "")
	// The server takes up a new ticket file a moment after it is written.
	if !testutil.Poll(10*time.Second, 50*time.Millisecond, func() bool {
		res, err := web.h.Client.Queue.Add(context.Background(), "proj:pending/02", "claude")
		return err == nil && !res.Refused
	}) {
		t.Fatal("proj:pending/02 was never queued")
	}

	job := web.clean(t, req)

	want := map[string]string{"proj:epic:pending": "The epic is queued or running"}
	if got := stayed(job); !maps.Equal(got, want) {
		t.Errorf("stayed = %v, want %v", got, want)
	}
	if archivedEpic(t, r.store, "pending") || !exists(wt) || gitIn(t, r.repo, "branch", "--list", "pending") == "" {
		t.Error("something of the queued epic is gone")
	}
}

func TestCleanupArchive_RefusesAQueuedEpic(t *testing.T) {
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "queued", "01", "first", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	h := servertest.StartWithStore(t, store, func(c *server.Config) { c.BudgetSoftLimit = 5 })
	servertest.RegisterTurn(h)
	h.Server.Budget().RecordSpend("spent", 6) // holds the launch, so the root stays queued
	ctx := context.Background()
	if res, err := h.Client.Queue.Add(ctx, "proj:queued/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}

	res, err := h.Client.Reads.ArchiveCleanupEpic(ctx, archiveReq("queued"))
	if err != nil || !res.Refused || res.Reason != ops.ReasonCleanupQueued || res.Message == "" {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	if archived, _ := tickets.ArchivedEpicNames(filepath.Join(store, "proj")); archived["queued"] {
		t.Errorf("queued epic archived")
	}
}
