// Package deadlocks remembers which queue roots are in deadlock.
package deadlocks

import (
	"sync"

	"github.com/elentok/gx/server/queue"
)

// Deadlocks is the roots now in deadlock, so a root logs deadlocked once per
// entry rather than on every claim pass.
type Deadlocks struct {
	mu    sync.Mutex
	roots map[queue.RootRef]bool
}

// Enter reports whether root was not already in deadlock.
func (d *Deadlocks) Enter(root queue.RootRef) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.roots[root] {
		return false
	}
	if d.roots == nil {
		d.roots = map[queue.RootRef]bool{}
	}
	d.roots[root] = true
	return true
}

// Leave forgets root.
func (d *Deadlocks) Leave(root queue.RootRef) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.roots, root)
}
