package archive_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

const twoSliceList = "slices:\n  - epic: two-impl\n    branch: two-impl\n  - epic: two-part-2\n    branch: two-part-2-branch\n"

// startTwo is a store whose Design two (at step) lists the Slices two-impl and
// two-part-2, both done and merged. extra epics are written first, so a clash
// store can already hold them in .archive.
func startTwo(t *testing.T, step string, archivedFirst ...string) rig {
	t.Helper()
	return startTwoWith(t, step, nil, archivedFirst...)
}

func startTwoWith(t *testing.T, step string, opts []func(*server.Config), archivedFirst ...string) rig {
	t.Helper()
	store := t.TempDir()
	proj := filepath.Join(store, "proj")
	for _, name := range archivedFirst {
		if err := os.MkdirAll(filepath.Join(proj, ".archive", name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	servertest.WriteCompleteEpic(t, store, "two")
	md := "---\nkind: map\ndesign_step: " + step + "\n" + twoSliceList + "---\n"
	if err := os.WriteFile(filepath.Join(proj, "two", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, slice := range []string{"two-impl", "two-part-2"} {
		servertest.WriteCompleteEpic(t, store, slice)
		if err := epicstamp.StampEpicFields(filepath.Join(proj, slice), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	return rig{rigs.StartDesignsIn(t, store, opts...), store}
}

func TestArchiveSlices_QueuedSecondSliceRefuses(t *testing.T) {
	r := startTwoWith(t, "done", []func(*server.Config){func(c *server.Config) { c.BudgetSoftLimit = 5 }})
	servertest.WriteTicket(t, r.store, "proj", "two-part-2", "01", "first", "")
	servertest.RegisterTurn(r.H)
	r.H.Server.Budget().RecordSpend("spent", 6) // holds the launch, so the root stays queued
	if res, err := r.H.Client.Queue.Add(r.Ctx, "proj:two-part-2/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	got := r.archive(t, true, false, "proj:two")[0]
	if got.Status != wire.TargetRefused || got.Reason != wire.ReasonArchiveImplNotArchivable || !strings.Contains(got.Message, "two-part-2") {
		t.Fatalf("archive = %+v, want impl-not-archivable naming two-part-2", got)
	}
	if len(r.archived(t)) != 0 {
		t.Fatal("a refused row moved a folder")
	}
}

func TestArchiveSlices_EitherAddressMovesTheDesignAndEverySliceAsOneRow(t *testing.T) {
	for _, addr := range []string{"proj:two", "proj:two-part-2"} {
		t.Run(addr, func(t *testing.T) {
			r := startTwo(t, "done")
			if got := r.archive(t, false, false, addr)[0]; got.Status != wire.TargetDone {
				t.Fatalf("archive = %+v", got)
			}
			a := r.archived(t)
			if !a["two"] || !a["two-impl"] || !a["two-part-2"] {
				t.Fatalf("archived = %v, want two, two-impl and two-part-2", a)
			}
			at := r.epic(t, "two").ArchivedAt
			if at.IsZero() || !at.Equal(r.epic(t, "two-impl").ArchivedAt) || !at.Equal(r.epic(t, "two-part-2").ArchivedAt) {
				t.Errorf("archived_at differs across the row")
			}
		})
	}
}

func TestArchiveSlices_OpenTicketInASecondSliceRefuses(t *testing.T) {
	r := startTwo(t, "done")
	servertest.WriteTicket(t, r.store, "proj", "two-part-2", "02", "open", "")
	got := r.archive(t, true, false, "proj:two")[0]
	if got.Reason != wire.ReasonArchiveImplNotArchivable {
		t.Fatalf("archive = %+v, want impl-not-archivable", got)
	}
	if len(r.archived(t)) != 0 {
		t.Fatal("a refused row moved a folder")
	}
}

func TestArchiveSlices_UnfinishedRetroOfASecondSliceRefuses(t *testing.T) {
	r := startTwo(t, "done")
	writeRetro(t, r.store, "01", "two-part-2", servertest.TicketOpts{Status: "open"})
	assertRetroRefuses(t, r, "proj:two-part-2", "proj:one-offs/01")
}

func TestArchiveSlices_UnfinishedDesignArchivesOnceEverySliceMerged(t *testing.T) {
	r := startTwo(t, "chart")
	// The Design has no completed_at, so every Slice must have merged.
	if err := epicstamp.ClearEpicFields(filepath.Join(r.store, "proj", "two-part-2"), "merged_at"); err != nil {
		t.Fatal(err)
	}
	if got := r.archive(t, true, true, "proj:two")[0]; got.Reason != wire.ReasonArchiveNotFinished {
		t.Fatalf("archive = %+v, want not-finished", got)
	}
	if err := epicstamp.StampEpicFields(filepath.Join(r.store, "proj", "two-part-2"), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if got := r.archive(t, true, false, "proj:two")[0]; got.Status != wire.TargetDone {
		t.Fatalf("archive = %+v, want done", got)
	}
}

func TestArchiveSlices_ClashRenamesTheFirstSliceWithItsDesignAndTheOthersAlone(t *testing.T) {
	r := startTwo(t, "done", "two", "two-part-2")
	got := r.archive(t, false, false, "proj:two")[0]
	if got.NewAddress != "proj:two-2" {
		t.Fatalf("archive = %+v, want new_address proj:two-2", got)
	}
	a := r.archived(t)
	for _, name := range []string{"two-2", "two-2-impl", "two-part-2-2"} {
		if !a[name] {
			t.Errorf("archived = %v, want %s", a, name)
		}
	}
	design := tickets.LoadEpicTicketMD(filepath.Join(r.store, "proj", ".archive", "two-2"))
	want := []struct{ epic, branch string }{{"two-2-impl", "two-impl"}, {"two-part-2-2", "two-part-2-branch"}}
	if len(design.Slices) != len(want) {
		t.Fatalf("slices = %+v, want %+v", design.Slices, want)
	}
	for i, w := range want {
		if s := design.Slices[i]; s.Epic != w.epic || s.Branch != w.branch {
			t.Errorf("slices[%d] = %+v, want %+v", i, s, w)
		}
	}
	if design.BranchName != "two" {
		t.Errorf("design branch_name = %q, want two", design.BranchName)
	}
	for _, slice := range []string{"two-2-impl", "two-part-2-2"} {
		if b := tickets.LoadEpicTicketMD(filepath.Join(r.store, "proj", ".archive", slice)).BranchName; b != "" {
			t.Errorf("%s branch_name = %q, want none", slice, b)
		}
	}
}

// A numbered Slice is not named after its Design's -impl pair, so a rename of
// the Design leaves it alone.
func TestArchiveSlices_ClashKeepsNumberedSliceNamesAndBranches(t *testing.T) {
	store := t.TempDir()
	proj := filepath.Join(store, "proj")
	if err := os.MkdirAll(filepath.Join(proj, ".archive", "big"), 0o755); err != nil {
		t.Fatal(err)
	}
	servertest.WriteCompleteEpic(t, store, "big")
	md := "---\nkind: map\ndesign_step: done\nslices:\n  - epic: big-impl-1\n    branch: big-impl-1\n  - epic: big-impl-2\n    branch: big-impl-2\n---\n"
	if err := os.WriteFile(filepath.Join(proj, "big", "ticket.md"), []byte(md), 0o644); err != nil {
		t.Fatal(err)
	}
	names := []string{"big-impl-1", "big-impl-2"}
	for _, slice := range names {
		servertest.WriteCompleteEpic(t, store, slice)
		if err := epicstamp.StampEpicFields(filepath.Join(proj, slice), map[string]any{"merged_at": time.Now().UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	r := rig{rigs.StartDesignsIn(t, store), store}

	if got := r.archive(t, false, false, "proj:big")[0]; got.NewAddress != "proj:big-2" {
		t.Fatalf("archive = %+v, want new_address proj:big-2", got)
	}
	slices := r.epic(t, "big-2").Slices
	if len(slices) != len(names) {
		t.Fatalf("slices = %+v, want %v", slices, names)
	}
	a := r.archived(t)
	for i, name := range names {
		if s := slices[i]; s.Epic != name || s.Branch != name || !a[name] {
			t.Errorf("slices[%d] = %+v, archived = %v, want %s", i, s, a, name)
		}
	}
	if got := r.unarchive(t, "proj:big-2")[0]; got.Status != wire.TargetDone {
		t.Fatalf("unarchive = %+v", got)
	}
	for _, name := range append([]string{"big-2"}, names...) {
		if !r.isActive(name) {
			t.Errorf("%s is not live", name)
		}
	}
}

// blockTicketLock puts a folder where the Design's ticket lock file goes, so the
// stamp and the Slice-list rename fail to lock it after the folder moved. The
// folder moves with the Design; reads and the move itself still work.
func blockTicketLock(t *testing.T, design string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(design, "ticket.md.lock"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestArchive_PostMoveWriteFailure(t *testing.T) {
	r := startTwo(t, "done", "two", "two-part-2")
	blockTicketLock(t, filepath.Join(r.store, "proj", "two"))
	got := r.archive(t, false, false, "proj:two")[0]
	if got.Status != wire.TargetFailed || got.NewAddress != "proj:two-2" {
		t.Fatalf("archive = %+v, want failed with new_address proj:two-2", got)
	}
	servertest.WaitForEvent(r.Ctx, t, r.Evs, wire.EventWorkspacesChanged, "")
	if a := r.archived(t); !a["two-2"] || !a["two-2-impl"] {
		t.Errorf("archived = %v, want the folders moved", a)
	}
}

func TestUnarchive_PostMoveWriteFailure(t *testing.T) {
	r := startTwo(t, "done")
	if got := r.archive(t, false, false, "proj:two")[0]; got.Status != wire.TargetDone {
		t.Fatalf("archive = %+v", got)
	}
	servertest.WriteCompleteEpic(t, r.store, "two")
	servertest.WriteCompleteEpic(t, r.store, "two-part-2")
	blockTicketLock(t, filepath.Join(r.store, "proj", ".archive", "two"))
	got := r.unarchive(t, "proj:two")[0]
	if got.Status != wire.TargetFailed || got.NewAddress != "proj:two-2" {
		t.Fatalf("unarchive = %+v, want failed with new_address proj:two-2", got)
	}
	servertest.WaitForEvent(r.Ctx, t, r.Evs, wire.EventWorkspacesChanged, "")
	if !r.isActive("two-2") || !r.isActive("two-2-impl") {
		t.Error("want the folders moved to their new names")
	}
}

func TestUnarchiveSlices_ClashAppliesTheSameRule(t *testing.T) {
	r := startTwo(t, "done")
	if got := r.archive(t, false, false, "proj:two")[0]; got.Status != wire.TargetDone {
		t.Fatalf("archive = %+v", got)
	}
	// Live names are taken again by new epics, so the row cannot return under them.
	servertest.WriteCompleteEpic(t, r.store, "two")
	servertest.WriteCompleteEpic(t, r.store, "two-part-2")
	got := r.unarchive(t, "proj:two-part-2")[0]
	if got.Status != wire.TargetDone || got.NewAddress != "proj:two-part-2-2" {
		t.Fatalf("unarchive = %+v, want done as two-part-2-2", got)
	}
	design := r.active(t, "two-2")
	want := []string{"two-2-impl", "two-part-2-2"}
	for i, w := range want {
		if i >= len(design.Slices) || design.Slices[i].Epic != w {
			t.Fatalf("slices = %+v, want epics %v", design.Slices, want)
		}
		if !r.isActive(w) {
			t.Errorf("%s is not live", w)
		}
	}
	if design.Slices[0].Branch != "two-impl" || design.Slices[1].Branch != "two-part-2-branch" {
		t.Errorf("branches changed: %+v", design.Slices)
	}
}
