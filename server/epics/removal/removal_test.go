package removal

import (
	"testing"
	"time"

	"github.com/elentok/gx/server/epics/prstate"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

type fakeQueue struct{ removed bool }

func (q fakeQueue) Removed(queue.RootRef) bool { return q.removed }
func (fakeQueue) Owed() []string               { return nil }

type noRuns struct{}

func (noRuns) Has(string) bool { return false }

// Guards the rule every read model shares: a merged epic is never Removed, and
// only a removed epic that waits for a merge or a PR gets the "Not queued" words.
func TestRemovedInfo(t *testing.T) {
	cases := []struct {
		name    string
		queued  bool // whether the queue says the root is removed
		merged  bool
		state   wire.EpicListState
		removed bool
		words   string
	}{
		{name: "not removed", state: wire.EpicListAwaitingMerge},
		{name: "awaiting merge", queued: true, state: wire.EpicListAwaitingMerge, removed: true, words: "Not queued · ready to merge"},
		{name: "awaiting PR", queued: true, state: wire.EpicListAwaitingPR, removed: true, words: "Not queued · ready for a PR"},
		{name: "other state", queued: true, state: wire.EpicListReady, removed: true},
		{name: "merged", queued: true, merged: true, state: wire.EpicListAwaitingMerge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := tickets.Epic{Name: "work"}
			if tc.merged {
				e.MergedAt = time.Unix(1, 0)
			}
			info := InfoOf(fakeQueue{tc.queued}, noRuns{}, queue.RootRef{Project: "proj", Epic: "work"}, e)
			if info.Removed != tc.removed {
				t.Errorf("Removed = %v, want %v", info.Removed, tc.removed)
			}
			if got := prstate.RemovedWords(info.Removed, tc.state); got != tc.words {
				t.Errorf("words = %q, want %q", got, tc.words)
			}
		})
	}
}
