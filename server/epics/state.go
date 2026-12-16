// Package epics holds the epic read models (list, detail, summary, needs-you)
// and the epic-state rules they share with the deadlock check.
//
// It sits below the scheduler and the session layers: what it needs from the
// root server arrives through Deps, never by importing the root.
package epics

import (
	"slices"
	"strings"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/tickets"
)

// IsPaused is tickets.Epic.IsPaused, the rule shared with ralph-loop and the
// Queue tab, except that map epics hold no work, so none of their tickets are.
func IsPaused(e tickets.Epic, t tickets.Ticket) bool {
	return e.HoldsLoopWork() && e.IsPaused(t)
}

// State is how far an epic can move.
type State int

const (
	// StateDone: no work remains (also every map epic, which holds none).
	StateDone State = iota
	// StateRunnable: a ticket is open or claimed, so the run can proceed.
	StateRunnable
	// StatePaused: nothing runnable, and a person can clear what remains.
	StatePaused
	// StateCycle: nothing runnable and nothing a person can clear, only blocked
	// tickets.
	StateCycle
	// StateWaiting: nothing runnable because the epic's own blocked_by names an
	// unreleased epic. Not a fault: the epic starts when that one lands.
	StateWaiting
)

// StateOf is the server's one rule for an epic's state; the deadlock check and
// the epic summary both derive from it. Precedence: done, running, paused,
// cycle, waiting, then any other blocked ticket as a cycle. A status it does
// not recognize counts as paused, never as a cycle: a person has to look at it.
func StateOf(e tickets.Epic) State {
	if !e.HoldsLoopWork() {
		return StateDone
	}
	var paused, hasCycle, waiting, blocked bool
	for _, t := range e.Tickets {
		status := e.RenderedStatus(t)
		if status.Paused() {
			paused = true
			continue
		}
		switch status {
		case tickets.StatusOpen, tickets.StatusClaimed:
			return StateRunnable
		case tickets.StatusDone, tickets.StatusCancelled:
		case tickets.StatusBlocked, tickets.StatusWaitingForChildren:
			blocked = true
			hasCycle = hasCycle || t.CycleErr != ""
			waiting = waiting || len(e.UnreleasedBlockers) > 0
		default:
			paused = true
		}
	}
	switch {
	case paused:
		return StatePaused
	case hasCycle:
		return StateCycle
	case waiting:
		return StateWaiting
	case blocked:
		return StateCycle
	}
	return StateDone
}

// TicketAddr is t's address under root.
func TicketAddr(root queue.RootRef, t tickets.Ticket) string {
	return root.String() + "/" + t.Identifier
}

// PausedTickets are e's tickets a person can clear.
func PausedTickets(e tickets.Epic) []tickets.Ticket {
	var out []tickets.Ticket
	for _, t := range e.Tickets {
		if IsPaused(e, t) {
			out = append(out, t)
		}
	}
	return out
}

// PausedReason names the paused tickets that hold e.
func PausedReason(root queue.RootRef, e tickets.Epic) string {
	var parts []string
	for _, t := range PausedTickets(e) {
		parts = append(parts, TicketAddr(root, t))
	}
	return "every remaining ticket is paused: " + strings.Join(parts, ", ")
}

// CycleReason names each waiting ticket of a blocked cycle with what it waits on.
func CycleReason(root queue.RootRef, e tickets.Epic) string {
	ctx := tickets.AddressContext{Project: root.Project, Epic: root.Epic}
	var parts []string
	forkParents := e.ForkParents()
	for _, t := range e.Tickets {
		if e.RenderedStatus(t) != tickets.StatusBlocked {
			continue
		}
		waits := slices.Clone(e.UnresolvedBlockers(t))
		if !e.ParentDone(t) {
			parent := *t.Parent
			if p, ok := forkParents.Of(t); ok {
				parent = p.DisplayNumber()
			}
			waits = append(waits, parent)
		}
		var on []string
		for _, b := range waits {
			if a, err := tickets.ParseAddress(b, ctx); err == nil {
				b = a.String()
			}
			on = append(on, b)
		}
		parts = append(parts, TicketAddr(root, t)+" waits on "+strings.Join(on, ", "))
	}
	return strings.Join(parts, "; ")
}

// DeadlockKind says how e is deadlocked: nothing schedulable and nothing
// running while work remains. Paused tickets make it all-paused, since a person
// can clear them; none makes it a blocked cycle. A Waiting epic is neither: it
// only waits for an unreleased blocker epic.
func DeadlockKind(e tickets.Epic) (events.Kind, bool) {
	switch StateOf(e) {
	case StatePaused:
		return events.AllPaused, true
	case StateCycle:
		return events.BlockedCycle, true
	case StateWaiting:
		// The blocker merging releases the epic with no person involved, so
		// there is nothing to recover. Listed so a new state cannot slip past
		// the default unnoticed.
		return "", false
	}
	return "", false
}

// PausedIDs lists the identifiers of e's paused tickets.
func PausedIDs(e tickets.Epic) []string {
	var ids []string
	for _, t := range PausedTickets(e) {
		ids = append(ids, t.Identifier)
	}
	return ids
}

// DeadlockReason names what holds e: the paused tickets for all-paused, and for
// a blocked cycle each waiting ticket with what it waits on.
func DeadlockReason(root queue.RootRef, e tickets.Epic, kind events.Kind) string {
	if kind == events.AllPaused {
		return PausedReason(root, e)
	}
	return CycleReason(root, e)
}
