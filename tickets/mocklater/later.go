package mocklater

// This file holds the rule; load.go reads what it needs from disk.

import (
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// StateKey names one state of one mock file.
type StateKey struct{ File, State string }

// DesignEpic is one epic of a design's list. An archived epic counts as finished.
type DesignEpic struct {
	Epic     tickets.Epic
	Archived bool
}

// LaterParts is the sorted parts per state that the check of ticketID leaves
// out: those only an unbuilt ticket lists, among the tickets of epic that depend
// on it and the epics after epic in design (the design's list, in its order).
func LaterParts(projectDir string, epic tickets.Epic, ticketID string, design []DesignEpic) map[StateKey][]string {
	later, others := map[StateKey][]string{}, map[StateKey][]string{}
	add := func(t tickets.Ticket, isLater bool) {
		into := others
		if isLater && !t.IsDone() {
			into = later
		}
		for _, u := range mockmisses.Units(projectDir, schema.ParseBody(t.Body)) {
			key := StateKey{u.File, u.State}
			into[key] = append(into[key], u.Parts...)
		}
	}
	dependent := dependents(epic, ticketID)
	for _, t := range epic.Tickets {
		add(t, dependent[t.Identifier])
	}
	after := false
	for _, d := range design {
		if d.Epic.Name == epic.Name {
			after = true
			continue
		}
		unfinished := after && !d.Archived && !d.Epic.AllDone()
		for _, t := range d.Epic.Tickets {
			add(t, unfinished)
		}
	}
	out := map[StateKey][]string{}
	for key, parts := range later {
		parts = slices.DeleteFunc(parts, func(p string) bool { return slices.Contains(others[key], p) })
		if len(parts) > 0 {
			slices.Sort(parts)
			out[key] = slices.Compact(parts)
		}
	}
	return out
}

// EndParts is LaterParts for the end check, which leaves out only what a later
// unfinished epic of the design builds.
func EndParts(projectDir string, epic tickets.Epic, design []DesignEpic) map[StateKey][]string {
	return LaterParts(projectDir, epic, "", design)
}

// dependents is the tickets of epic that wait for id, through blocked_by and
// parent edges. A fork has no blocked_by of its own, so it takes its parent's
// place: what waits for the parent waits for it too.
func dependents(epic tickets.Epic, id string) map[string]bool {
	byID := map[string]tickets.Ticket{}
	for _, t := range epic.Tickets {
		byID[t.Identifier] = t
	}
	lineage := map[string]bool{}
	for t, ok := byID[id]; ok && !lineage[t.Identifier]; {
		lineage[t.Identifier] = true
		if t.Parent == nil {
			break
		}
		t, ok = byID[*t.Parent]
	}
	out := map[string]bool{}
	for _, start := range epic.Tickets {
		if lineage[start.Identifier] {
			continue
		}
		seen := map[string]bool{}
		queue := []tickets.Ticket{start}
		for len(queue) > 0 && !out[start.Identifier] {
			t := queue[0]
			queue = queue[1:]
			if seen[t.Identifier] {
				continue
			}
			seen[t.Identifier] = true
			if t.Parent != nil {
				if *t.Parent == id {
					out[start.Identifier] = true
				}
				if p, ok := byID[*t.Parent]; ok {
					queue = append(queue, p)
				}
			}
			for _, b := range epic.Tickets {
				if slices.ContainsFunc(t.BlockedBy, func(token string) bool { return names(token, b) }) {
					out[start.Identifier] = out[start.Identifier] || lineage[b.Identifier]
					queue = append(queue, b)
				}
			}
		}
	}
	return out
}

// names says whether a blocked_by token means t; a bare number means the whole
// family.
func names(token string, t tickets.Ticket) bool {
	if n, err := strconv.Atoi(strings.TrimSpace(token)); err == nil {
		return n == t.Number
	}
	return strings.TrimSpace(token) == t.Identifier
}
