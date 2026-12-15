package sched

import (
	"sync"

	"github.com/elentok/gx/ralphloop/schedule"
	"github.com/elentok/gx/tickets"
)

// frontierCache keeps each epic's frontier between claim passes. The pass runs
// every poll tick and used to recompute the frontier of an epic once per root
// and once more per queued judge, though nothing had changed.
//
// An entry is valid while the index generation is the one it was stored under
// and the epic is the very slice of tickets the last scan installed. The index
// never edits a scanned epic in place, so the same backing array means the same
// tickets. An epic that did not come from the index (a fresh load) has a new
// slice, so it never hits.
type frontierCache struct {
	mu      sync.Mutex
	gen     uint64
	entries map[string]frontierEntry
	// computed counts the frontiers built, for tests.
	computed int
}

type frontierEntry struct {
	first    *tickets.Ticket
	n        int
	frontier []tickets.Ticket
}

// frontierOf is schedule.Frontier(e), reused while the index generation and the
// epic's tickets are unchanged. The generation is read before the epic, so a
// scan that lands in between only makes the entry miss later.
func (s *Scheduler) frontierOf(gen uint64, e tickets.Epic) []tickets.Ticket {
	c := &s.frontiers
	var first *tickets.Ticket
	if len(e.Tickets) > 0 {
		first = &e.Tickets[0]
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil || c.gen != gen {
		c.entries, c.gen = map[string]frontierEntry{}, gen
	}
	if old, ok := c.entries[e.Path]; ok && old.first == first && old.n == len(e.Tickets) {
		return old.frontier
	}
	f := schedule.Frontier(e)
	c.computed++
	c.entries[e.Path] = frontierEntry{first: first, n: len(e.Tickets), frontier: f}
	return f
}

// generation is the index generation, 0 without an index.
func (s *Scheduler) generation() uint64 {
	if s.Index == nil {
		return 0
	}
	return s.Index.Generation()
}
