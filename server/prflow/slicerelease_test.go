package prflow_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

// holdSecondSlice makes the rig's epic-a the first Slice of a Design, queues the
// ticket of the second Slice (epic-b) and checks that it is held.
func holdSecondSlice(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	servertest.WriteTicketWith(t, f.Store, "proj", "epic-b", "01", "next", servertest.TicketOpts{})
	servertest.WriteEpicBlockedBy(t, f.Store, "proj", "epic-b", "epic-a")
	rigs.WriteSlicedDesign(t, f.Store, "proj", "epic-a", "epic-b")
	setProject(t, f, `,"delivery":"pr","landing":"on-done"`)
	if res, err := f.H.Client.Queue.Add(t.Context(), "proj:epic-b/01", "claude"); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	assertHeldByFirstSlice(t, f)
}

func assertHeldByFirstSlice(t *testing.T, f *rigs.PRFlow) {
	t.Helper()
	detail, err := f.H.Client.Reads.EpicDetail(t.Context(), "proj:epic-b")
	if err != nil || len(detail.Blockers) != 1 || detail.Blockers[0].Name != "epic-a" {
		t.Fatalf("second Slice blockers = %+v, %v, want epic-a", detail.Blockers, err)
	}
}

func awaitSecondSliceBase(t *testing.T, f *rigs.PRFlow, sha string) {
	t.Helper()
	path := filepath.Join(f.Store, "proj", "epic-b", "issues", "01-next.md")
	servertest.WaitUntil(t, "the second Slice to start from main@"+sha, func() bool {
		return strings.Contains(servertest.ReadFile(t, path), "resolved_base: main@"+sha)
	})
}

// Large: the next Slice could start before the PR merges, or from a stale main without it; only the watcher and scheduler
// running together over a real origin show it.
func TestMerged_TheNextSliceIsHeldUntilThePRMergesThenStartsFromTheFetchedTrunk(t *testing.T) {
	f := openRig(t, "")
	openPR(f)
	f.StampPR(t, 5, prURL)
	holdSecondSlice(t, f)
	f.Tick(t)
	assertHeldByFirstSlice(t, f)

	sha := f.Origin.SimulateSquashMerge("epic-a")
	f.Tick(t)

	awaitSecondSliceBase(t, f, sha)
}

// Large: a hand-marked merge could leave the next Slice held, or start it from a stale main; only mark-merged and the
// scheduler running together over a real origin show it.
func TestMarkMerged_TheNextSliceStartsFromTheFetchedTrunk(t *testing.T) {
	f, sha := handMergedRig(t)
	holdSecondSlice(t, f)

	if res := markMerged(t, f); res.Refused {
		t.Fatalf("refused: %+v", res)
	}

	awaitSecondSliceBase(t, f, sha)
}
