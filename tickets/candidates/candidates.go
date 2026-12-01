// Package candidates lists the tickets of a project that a follow-up can
// duplicate, and says which tickets are still unbuilt.
package candidates

import (
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// Kind is why a ticket is a duplicate candidate.
type Kind string

const (
	KindFollowUp Kind = "follow-up" // an open follow-up
	KindUnbuilt  Kind = "unbuilt"   // an unbuilt ticket made from follow-ups
	KindBacklog  Kind = "backlog"   // an open Backlog ticket
)

// Candidate is one row of the list. A ticket made from several follow-ups has
// its own row and one more for each of them, as its title names only the first.
// Such a row holds the follow-up's current address and ticket; for a follow-up
// that no loaded epic holds, its original address and the batch ticket.
type Candidate struct {
	Kind    Kind
	Address tickets.Address
	Ticket  tickets.Ticket
	// NotePath is the file a "seen again" note on this row goes in: the batch
	// ticket's for a follow-up inside it, else Ticket's.
	NotePath string
}

// Unbuilt reports whether the code of e's ticket t is still to reach trunk. A
// project without git has no trunk, so there a done ticket is built.
func Unbuilt(e tickets.Epic, t tickets.Ticket, noGit bool) bool {
	switch {
	case t.IsCancelled():
		return false
	case noGit:
		return !t.IsDone()
	}
	return e.MergedAt.IsZero()
}

// List is the duplicate candidates of project. live and archived are its loaded
// epics: tickets.LoadResolved and tickets.LoadArchived.
func List(project string, live, archived []tickets.Epic, noGit bool) []Candidate {
	all := slices.Concat(live, archived)
	var out []Candidate
	add := func(kind Kind, e tickets.Epic, t tickets.Ticket) {
		address := tickets.Address{Project: project, Epic: e.Name, ID: t.Identifier}
		out = append(out, Candidate{Kind: kind, Address: address, Ticket: t, NotePath: t.FilePath()})
	}
	for i, e := range all {
		isLive := i < len(live)
		for _, t := range e.Tickets {
			// The two follow-up epics hold follow-ups, never tickets made from them.
			switch {
			case e.Name == tickets.FollowUpsEpic:
				if isLive && (t.Status == string(schema.StatusDraft) || t.Status == string(schema.StatusOpen)) {
					add(KindFollowUp, e, t)
				}
				continue
			case e.Name == tickets.ArchivedFollowUpsEpic:
				continue
			}
			made := followUpOrigins(t)
			switch {
			case isLive && e.IsBacklog && !t.IsTerminal():
				add(KindBacklog, e, t)
			case len(made) > 0 && Unbuilt(e, t, noGit):
				add(KindUnbuilt, e, t)
			default:
				continue
			}
			if len(made) < 2 {
				continue
			}
			kind := out[len(out)-1].Kind
			for _, orig := range made {
				if holder, f, ok := archivedFollowUp(all, orig); ok {
					add(kind, holder, f)
					out[len(out)-1].NotePath = t.FilePath()
				} else {
					out = append(out, Candidate{Kind: kind, Address: orig, Ticket: t, NotePath: t.FilePath()})
				}
			}
		}
	}
	return out
}

// followUpOrigins is the follow-ups t was made from.
func followUpOrigins(t tickets.Ticket) []tickets.Address {
	var out []tickets.Address
	for _, raw := range t.OriginalAddress {
		if addr, err := tickets.ParseAddress(raw, tickets.AddressContext{}); err == nil && addr.Epic == tickets.FollowUpsEpic {
			out = append(out, addr)
		}
	}
	return out
}

// archivedFollowUp finds the promoted follow-up first filed at orig. A closed
// follow-up's address is reused, so only a promoted one counts.
func archivedFollowUp(all []tickets.Epic, orig tickets.Address) (tickets.Epic, tickets.Ticket, bool) {
	for _, e := range all {
		if e.Name != tickets.ArchivedFollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			if tickets.IsPromoted(t) && tickets.IsOriginal(t, orig) {
				return e, t, true
			}
		}
	}
	return tickets.Epic{}, tickets.Ticket{}, false
}
