// Package proctest provides a process table for runner tests.
package proctest

import (
	"maps"
	"sync"
	"testing"

	"github.com/elentok/gx/nativerunner/proctable"
)

// Table holds simulated process identities. Its zero value is an empty table.
type Table struct {
	mu         sync.Mutex
	procs      map[int]proctable.Process
	nextLaunch *proctable.Process
}

func New(procs map[int]proctable.Process) *Table {
	return &Table{procs: maps.Clone(procs)}
}

// ForLaunch learns a fake agent's PID on the first lookup, when the runner
// records the launch. The same identity is available to restarted runners.
func ForLaunch(t *testing.T, process proctable.Process) *Table {
	t.Helper()
	table := &Table{procs: make(map[int]proctable.Process), nextLaunch: &process}
	t.Cleanup(func() {
		table.mu.Lock()
		clear(table.procs)
		table.nextLaunch = nil
		table.mu.Unlock()
	})
	return table
}

func (t *Table) Lookup(pid int) (proctable.Process, bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	proc, ok := t.procs[pid]
	if !ok && t.nextLaunch != nil {
		proc, ok = *t.nextLaunch, true
		t.procs[pid] = proc
		t.nextLaunch = nil
	}
	return proc, ok, nil
}

func (t *Table) Set(pid int, process proctable.Process) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.procs == nil {
		t.procs = make(map[int]proctable.Process)
	}
	t.procs[pid] = process
}

func (t *Table) Remove(pid int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.procs, pid)
}
