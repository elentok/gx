package slicepages

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/spec"
)

// removedDone is the list scenario with Slice2 removed from the queue, every
// ticket done and nothing merged: the epic waits in Needs you with Merge. The
// removed set is seeded directly because a queued, finished epic could merge
// before the flow looks at it.
func removedDone() spec.Scenario {
	sc := list()
	for i := range sc.Epics {
		if sc.Epics[i].Name == Slice2 {
			sc.Epics[i].Tickets = numbered(7, 7, doneTime)
		}
	}
	addr := project + ":" + Slice2
	sc.EpicMeta[addr] += "completed_at: " + doneTime.Format(stampLayout) + "\n"
	sc.Queue = nil
	sc.GitSetup = func(git spec.Git, repo string) error {
		return spec.CommitOnBranch(git, repo, Slice2, "slice-2.txt", "work\n")
	}
	sc.StoreSeed = func(_, stateDir string) error {
		return os.WriteFile(filepath.Join(stateDir, "queue-removed.json"), []byte(`["`+addr+`"]`), 0o600)
	}
	return sc
}
