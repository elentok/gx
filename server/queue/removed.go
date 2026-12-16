package queue

import (
	"maps"
	"path/filepath"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

const removedFileName = "queue-removed.json"

// A removed epic is one a Person took off the queue whole. The set lives in its
// own state file beside the queue file. Saving it before the queue on a removal,
// and dropping at load the mark of any epic that has an entry, means a crash
// between the two files never leaves a false mark.

// Removed reports whether a Person removed root and nothing has queued or merged it since.
func (q *Queue) Removed(root RootRef) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.removed[root.String()]
}

// WriteUnlessRemoved is Write, except that it changes nothing when root is
// removed. The check runs under the queue lock, so a removal cannot slip in
// between it and the write.
func WriteUnlessRemoved(q *Queue, root RootRef, address string, mutate func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult)) (wire.QueueResult, error) {
	return q.Write(address, func(items []wire.QueueItem) ([]wire.QueueItem, *wire.QueueResult) {
		if q.removed[root.String()] {
			return nil, &wire.QueueResult{}
		}
		return mutate(items)
	})
}

// RemovedRoots lists the removed epics, sorted.
func (q *Queue) RemovedRoots() []RootRef {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]RootRef, 0, len(q.removed))
	for k := range q.removed {
		if r, err := ParseRootRef(k); err == nil {
			out = append(out, r)
		}
	}
	return sortRoots(out)
}

// ClearRemoved drops root's mark; a merge calls it, as a merged epic has no entry to clear it.
func (q *Queue) ClearRemoved(root RootRef) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.removed[root.String()] {
		return nil
	}
	var err error
	q.removed, err = removedSet(q.stateDir).without(q.removed, root.String())
	return err
}

func cloneSet(s map[string]bool) map[string]bool {
	out := make(map[string]bool, len(s)+1)
	maps.Copy(out, s)
	return out
}

// rootOfAddr is the root of a queued address; a bad address has the zero root.
func rootOfAddr(addr string) RootRef {
	a, err := tickets.ParseQueuedAddress(addr)
	if err != nil {
		return RootRef{}
	}
	return RootOf(a)
}

// rootsOf is the set of roots that have an entry in items.
func rootsOf(items []wire.QueueItem) map[RootRef]bool {
	out := map[RootRef]bool{}
	for _, it := range items {
		if a, err := tickets.ParseQueuedAddress(it.Address); err == nil {
			out[RootOf(a)] = true
		}
	}
	return out
}

// clearMarks is the removed set after items go from cur to next: any write
// clears the mark of an epic with an entry.
func (q *Queue) clearMarks(_, next []wire.QueueItem) map[string]bool {
	out := cloneSet(q.removed)
	for r := range rootsOf(next) {
		delete(out, r.String())
	}
	return out
}

// markEmptied is clearMarks, and it marks each epic the write leaves with no entry.
func (q *Queue) markEmptied(cur, next []wire.QueueItem) map[string]bool {
	out := q.clearMarks(cur, next)
	after := rootsOf(next)
	for r := range rootsOf(cur) {
		if !after[r] && r.Mergeable() {
			out[r.String()] = true
		}
	}
	return out
}

// clearedRoots is the roots marked in prev and not in next, sorted.
func clearedRoots(prev, next map[string]bool) []RootRef {
	var out []RootRef
	for k := range prev {
		if r, err := ParseRootRef(k); err == nil && !next[k] {
			out = append(out, r)
		}
	}
	return sortRoots(out)
}

// QueuedRoots is the roots that have an entry in items, sorted.
func QueuedRoots(items []wire.QueueItem) []RootRef {
	var out []RootRef
	for r := range rootsOf(items) {
		out = append(out, r)
	}
	return sortRoots(out)
}

func removedSet(stateDir string) persistedSet {
	return persistedSet{filepath.Join(stateDir, removedFileName)}
}

// loadRemoved reads the set and drops the mark of any epic that has an entry in items.
func loadRemoved(stateDir string, items []wire.QueueItem) (map[string]bool, error) {
	set, err := removedSet(stateDir).load()
	if err != nil {
		return nil, err
	}
	for r := range rootsOf(items) {
		delete(set, r.String())
	}
	return set, nil
}
