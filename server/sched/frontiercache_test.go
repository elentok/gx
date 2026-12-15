package sched

import (
	"testing"

	"github.com/elentok/gx/tickets"
)

func frontierEpic(statuses ...string) tickets.Epic {
	e := tickets.Epic{Name: "e", Path: "/store/proj/e"}
	for i, st := range statuses {
		e.Tickets = append(e.Tickets, tickets.Ticket{Number: i + 1, Identifier: string(rune('a' + i)), Status: st})
	}
	return e
}

func TestFrontierOf_ReusedUntilGenerationOrTicketsChange(t *testing.T) {
	s := &Scheduler{}
	e := frontierEpic("open", "open")
	if got := s.frontierOf(1, e); len(got) != 2 {
		t.Fatalf("frontier = %d tickets, want 2", len(got))
	}
	// An unchanged pass, as many judges and roots would make it.
	for range 5 {
		s.frontierOf(1, e)
	}
	if s.frontiers.computed != 1 {
		t.Fatalf("computed = %d after unchanged passes, want 1", s.frontiers.computed)
	}
	// A rescan moves the generation.
	s.frontierOf(2, e)
	if s.frontiers.computed != 2 {
		t.Fatalf("computed = %d after a rescan, want 2", s.frontiers.computed)
	}
	// A different tickets slice under the same generation (a fresh load) misses.
	next := frontierEpic("done", "open")
	if got := s.frontierOf(2, next); len(got) != 1 || got[0].Identifier != "b" {
		t.Fatalf("frontier of changed epic = %+v, want only b", got)
	}
	if s.frontiers.computed != 3 {
		t.Fatalf("computed = %d after a changed epic, want 3", s.frontiers.computed)
	}
}
