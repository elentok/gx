package merge_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/merge"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets"
)

// Large: leftover markers could count as a resolved conflict, which needs a real conflicted checkout.
func TestTrunkConflict_MarkersLeftPauseTheTicketAndKeepTheBackup(t *testing.T) {
	t.Parallel()
	var f *schedFixture
	f = stashMergeFixtureWith(t, func(_ *schedFixture, _ *servertest.Turn) {
		reportIteration(t, f.TicketFile(t, "02"), "finished") // the markers are still there
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.Subscribe(ctx, t)
	if res, err := f.H.Client.Tickets.EpicStashMerge(ctx, "proj:"+schedEpic); err != nil || res.Refused {
		t.Fatalf("stash-merge = %+v, %v", res, err)
	}

	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationPaused, "proj:"+schedEpic+"/02")

	md := servertest.ReadFile(t, f.TicketFile(t, "02"))
	if !strings.Contains(md, "status: paused") || !strings.Contains(md, "pause_reason: conflict-markers") {
		t.Errorf("ticket not paused conflict-markers:\n%s", md)
	}
	if refs := f.backupRefs(t); len(refs) != 1 {
		t.Errorf("backup refs = %v, want the ref kept while the ticket is open", refs)
	}
	if merged := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic)).MergedAt; !merged.IsZero() {
		t.Errorf("root merged_at = %v while markers are left", merged)
	}
}

// Large: a resolved conflict could leave the backup or skip the landing, which needs a real conflicted checkout.
func TestTrunkConflict_NoMarkersLeftMakesTheTicketDoneDeletesTheBackupAndLandsTheEpic(t *testing.T) {
	t.Parallel()
	var f *schedFixture
	f = stashMergeFixtureWith(t, func(_ *schedFixture, p *servertest.Turn) {
		testutil.WriteFile(t, p.Cwd, "same.txt", "resolved")
		reportIteration(t, f.TicketFile(t, "02"), "finished")
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.Subscribe(ctx, t)
	if res, err := f.H.Client.Tickets.EpicStashMerge(ctx, "proj:"+schedEpic); err != nil || res.Refused {
		t.Fatalf("stash-merge = %+v, %v", res, err)
	}

	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if md := servertest.ReadFile(t, f.TicketFile(t, "02")); !strings.Contains(md, "status: done") {
		t.Errorf("ticket not done:\n%s", md)
	}
	if refs := f.backupRefs(t); len(refs) != 0 {
		t.Errorf("backup refs = %v, want the ref deleted once the ticket is done", refs)
	}
	if merged := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic)).MergedAt; merged.IsZero() {
		t.Error("root has no merged_at")
	}
}

// Large: start over could lose the backed-up local files, which needs a real conflicted checkout.
func TestTrunkConflict_StartOverRestoresTheBackupMarksDoneAndLandsTheEpic(t *testing.T) {
	t.Parallel()
	// The agent reports nothing, so the ticket stays open on its pause.
	f := stashMergeFixtureWith(t, func(*schedFixture, *servertest.Turn) {})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.Subscribe(ctx, t)
	if res, err := f.H.Client.Tickets.EpicStashMerge(ctx, "proj:"+schedEpic); err != nil || res.Refused {
		t.Fatalf("stash-merge = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationPaused, "proj:"+schedEpic+"/02")
	if got := f.read(t, "same.txt"); !strings.Contains(got, "<<<<<<<") {
		t.Fatalf("same.txt = %q, want conflict markers", got)
	}

	res, err := f.H.Client.Admin.Repair(ctx, "start-over", wire.RepairRequest{Address: "proj:" + schedEpic + "/02", Reason: "give up"})
	if err != nil || res.Refused {
		t.Fatalf("start-over = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventRootCompleted, "proj:"+schedEpic)

	if got := f.read(t, "same.txt"); got != "local" {
		t.Errorf("same.txt = %q, want the backed-up local edit", got)
	}
	if md := servertest.ReadFile(t, f.TicketFile(t, "02")); !strings.Contains(md, "status: done") {
		t.Errorf("ticket not done:\n%s", md)
	}
	if refs := f.backupRefs(t); len(refs) != 0 {
		t.Errorf("backup refs = %v, want the ref deleted", refs)
	}
	if merged := tickets.LoadEpicTicketMD(filepath.Join(f.Store, "proj", schedEpic)).MergedAt; merged.IsZero() {
		t.Error("root has no merged_at")
	}
}

// Large: pruning could delete the backup of an open ticket, which needs real backup refs.
func TestTrunkConflict_PruneKeepsAnOldRefOfAnOpenTicket(t *testing.T) {
	t.Parallel()
	// The agent reports nothing, so the ticket stays open.
	f := stashMergeFixtureWith(t, func(*schedFixture, *servertest.Turn) {})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	evs := f.Subscribe(ctx, t)
	if res, err := f.H.Client.Tickets.EpicStashMerge(ctx, "proj:"+schedEpic); err != nil || res.Refused {
		t.Fatalf("stash-merge = %+v, %v", res, err)
	}
	servertest.WaitForEvent(ctx, t, evs, wire.EventIterationPaused, "proj:"+schedEpic+"/02")
	late := time.Now().Add(90 * 24 * time.Hour)

	merge.LandingOf(f.H.Server.Merger()).PruneBackups(f.Repo, late)
	if refs := f.backupRefs(t); len(refs) != 1 {
		t.Fatalf("backup refs = %v, want the open ticket's ref kept", refs)
	}

	path := f.TicketFile(t, "02")
	body := strings.Replace(servertest.ReadFile(t, path), "status: paused\n", "status: done\n", 1)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	merge.LandingOf(f.H.Server.Merger()).PruneBackups(f.Repo, late)
	if refs := f.backupRefs(t); len(refs) != 0 {
		t.Errorf("backup refs = %v, want the old ref pruned once the ticket is done", refs)
	}
}
