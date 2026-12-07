package designs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

// startPlannedAt is startDesignsAt for a Design with no Slice list, whose
// manifest plans map-impl-1 (one ticket) then map-impl-2 (two tickets). The
// map-impl epic is an unrelated one that must not be taken for the Design's.
func startPlannedAt(t *testing.T, step string, opts ...func(*server.Config)) designsFixture {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "map", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "map-impl", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "map-impl-1", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "map-impl-2", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "map-impl-2", "02", "second", "")
	writeMapStep(t, store, "map", step)
	rigs.WritePlannedSplit(t, filepath.Join(store, "proj", "map"), "map")
	return startDesignsIn(t, store, opts...)
}

func TestDesignsOpen_AfterBranchWithAPlannedSplit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, branch string
		past         bool
	}{
		{"the unsplit impl branch", "map-impl", false},
		{"a planned slice's branch", "map-impl-2", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := startPlannedAt(t, "create-tickets")
			gitOut(t, f.repo, "branch", tc.branch)
			res := f.open(t, "proj:map", false)
			if res.Refused || res.Session == nil {
				t.Fatalf("open = %+v", res)
			}
			dir, _ := readMeta(t, f.h, res.Session.ID)["dir"].(string)
			if got := dir == f.repo; got != tc.past {
				t.Errorf("dir = %q, in trunk checkout = %v, want %v", dir, got, tc.past)
			}
		})
	}
}

func TestDesignCleanup_PlannedSplitChecksPatchesAgainstTheFirstSliceBranch(t *testing.T) {
	t.Parallel()
	f := startPlannedAt(t, "create-tickets")
	dir, id := f.openDesignWorktree(t, false)
	gitOut(t, f.repo, "branch", "map-impl-1", "map-design")
	if err := os.WriteFile(filepath.Join(dir, "late.md"), []byte("late\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, dir, "add", "late.md")
	gitOut(t, dir, "commit", "-m", "late design work")
	f.stop(t, id)
	f.waitForCleanupWarning(t)
	if !f.designKept(t, dir) {
		t.Errorf("design worktree or branch removed")
	}
	if log := f.serverLog(t); !strings.Contains(log, "not in map-impl-1") {
		t.Errorf("warning does not name map-impl-1:\n%s", log)
	}
}

func TestDesignReady_PlannedSplitNamesTheFirstSliceAndSumsTheCount(t *testing.T) {
	t.Parallel()
	hook := rigs.NewSlackHook(t)
	gate := filepath.Join(t.TempDir(), "gate.json")
	r := newReadyRig(t, startPlannedAt(t, "create-tickets", chatTo(hook, gate)), hook, gate)
	r.f.setDesignStepBranch(t)
	posts := r.hook.PostsSince(r.started)
	if len(posts) != 1 {
		t.Fatalf("posts = %q, want one Ready", posts)
	}
	for _, want := range []string{"📦 Ready map-impl-1", "The design is finished. 3 tickets are ready to queue.", r.f.base + "/#/e/proj:map-impl-1"} {
		if !strings.Contains(posts[0], want) {
			t.Errorf("post lacks %q:\n%s", want, posts[0])
		}
	}
}

func TestDesignReady_PlannedSplitSeedScanMarksTheFirstSlice(t *testing.T) {
	t.Parallel()
	hook := rigs.NewSlackHook(t)
	gate := filepath.Join(t.TempDir(), "gate.json")
	r := newReadyRig(t, startPlannedAt(t, "branch", chatTo(hook, gate)), hook, gate)
	r.rescan(t)
	if got := r.quiet(); len(got) != 0 {
		t.Errorf("posts = %q, want none", got)
	}
	if !gateHasMark(gate, "design-ready:proj/map-impl-1") {
		t.Errorf("the seed scan should mark the first planned Slice")
	}
}
