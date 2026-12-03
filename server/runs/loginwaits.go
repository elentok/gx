package runs

import (
	"maps"
	"slices"
	"sync"
)

// LoginWaits holds the tickets that wait for the Claude login with no tracked
// run to carry the wait: a recovery holding its remedy. Two recoveries of one
// ticket can wait at once, so each waiter has its own mark.
type LoginWaits struct {
	mu      sync.Mutex
	next    int
	waiters map[string]map[int]func() bool
}

// Add marks address until done is called. The mark counts only while active
// reports true.
func (w *LoginWaits) Add(address string, active func() bool) (done func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.waiters == nil {
		w.waiters = map[string]map[int]func() bool{}
	}
	if w.waiters[address] == nil {
		w.waiters[address] = map[int]func() bool{}
	}
	w.next++
	id := w.next
	w.waiters[address][id] = active
	return func() {
		w.mu.Lock()
		defer w.mu.Unlock()
		delete(w.waiters[address], id)
		if len(w.waiters[address]) == 0 {
			delete(w.waiters, address)
		}
	}
}

// Has reports whether a waiter of address is still active.
func (w *LoginWaits) Has(address string) bool {
	w.mu.Lock()
	active := slices.Collect(maps.Values(w.waiters[address]))
	w.mu.Unlock()
	// Called outside the lock: active reads the ticket store.
	return slices.ContainsFunc(active, func(f func() bool) bool { return f() })
}

// List is the marked addresses, sorted. Has says which of them are active.
func (w *LoginWaits) List() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Sorted(maps.Keys(w.waiters))
}
