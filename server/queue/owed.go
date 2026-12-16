package queue

import (
	"path/filepath"
	"slices"

	"github.com/elentok/gx/server/wire"
)

const owedFileName = "queue-owed.json"

// LockClaims is the one lock the claim of a ticket and the queue verbs share. A
// claim holds it from its check that the epic has an entry until its slot is
// reserved, so a removal never lands between the check and the claim write.
// Take it after the claim and adoption locks, never before them.
func (q *Queue) LockClaims() (unlock func()) {
	q.claimMu.Lock()
	return q.claimMu.Unlock
}

// Owe records that the ticket at addr, whose epic has no queue entry, is owed a
// relaunch: a restart reopened its empty claim and nothing else would claim it.
// It does nothing for an epic that still has an entry.
func (q *Queue) Owe(addr string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if rootsOf(q.items)[rootOfAddr(addr)] || q.owed[addr] {
		return nil
	}
	var err error
	q.owed, err = owedSet(q.stateDir).with(q.owed, addr)
	return err
}

// Owed lists the tickets owed a relaunch, sorted.
func (q *Queue) Owed() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]string, 0, len(q.owed))
	for k := range q.owed {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Admits reports whether a claim of the ticket at addr may go ahead: its epic
// has a queue entry, or the ticket is owed a relaunch.
func (q *Queue) Admits(addr string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.owed[addr] || rootsOf(q.items)[rootOfAddr(addr)]
}

// ClearOwed ends the debt of addr.
func (q *Queue) ClearOwed(addr string) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.owed[addr] {
		return nil
	}
	var err error
	q.owed, err = owedSet(q.stateDir).without(q.owed, addr)
	return err
}

// nextOwed is the owed set once items are the queue: an epic with an entry owes nothing.
func nextOwed(owed map[string]bool, items []wire.QueueItem) map[string]bool {
	if len(owed) == 0 {
		return owed
	}
	queued := rootsOf(items)
	out := cloneSet(owed)
	for a := range out {
		if queued[rootOfAddr(a)] {
			delete(out, a)
		}
	}
	return out
}

func owedSet(stateDir string) persistedSet {
	return persistedSet{filepath.Join(stateDir, owedFileName)}
}
