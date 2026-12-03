// Package candidates lists the tickets of a project that a follow-up can
// duplicate, and says which tickets are still unbuilt.
package candidates

import (
	"slices"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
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
	// Origin is the follow-up an unbuilt ticket's row stands for: its "### From"
	// part of the ticket takes the note. Zero for any other row.
	Origin tickets.Address
}

// Unbuilt reports whether the work of e's ticket t is still to be done or to
// reach trunk. A cancelled ticket never is. In a project without git or in a
// one-offs epic no code waits to land, so only a ticket that is not done is
// unbuilt. Elsewhere every other ticket is, until e's code is on trunk.
func Unbuilt(e tickets.Epic, t tickets.Ticket, noGit bool) bool {
	switch {
	case t.IsCancelled():
		return false
	case noGit, oneoff.IsOneOffsEpicName(e.Name):
		return !t.IsDone()
	}
	return holdsUnlandedCode(e, noGit)
}

// holdsUnlandedCode reports whether e holds code that may still have to reach
// trunk. A project without git has no trunk. One-offs run commitless, so their
// epics never merge and their merged_at says nothing.
func holdsUnlandedCode(e tickets.Epic, noGit bool) bool {
	return !noGit && !oneoff.IsOneOffsEpicName(e.Name) && e.MergedAt.IsZero()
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
				if len(made) == 1 {
					out[len(out)-1].Origin = made[0]
				}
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
				} else {
					out = append(out, Candidate{Kind: kind, Address: orig, Ticket: t})
				}
				row := &out[len(out)-1]
				row.NotePath = t.FilePath()
				if kind == KindUnbuilt {
					row.Origin = orig
				}
			}
		}
	}
	return out
}

// Made is one promoted follow-up of an unbuilt ticket: the ticket made from it
// and the closed follow-up itself, which holds the title, Problem and dedupe key.
type Made struct {
	Address  tickets.Address // the unbuilt ticket
	Ticket   tickets.Ticket
	Origin   tickets.Address // the follow-up's original address
	FollowUp tickets.Ticket
}

// MadeFrom lists, for every unbuilt ticket made from follow-ups, one row per
// promoted follow-up it came from.
func MadeFrom(project string, live, archived []tickets.Epic, noGit bool) []Made {
	all := slices.Concat(live, archived)
	var out []Made
	for _, e := range all {
		if e.Name == tickets.FollowUpsEpic || e.Name == tickets.ArchivedFollowUpsEpic {
			continue
		}
		for _, t := range e.Tickets {
			made := followUpOrigins(t)
			if len(made) == 0 || !Unbuilt(e, t, noGit) {
				continue
			}
			for _, orig := range made {
				if _, f, ok := archivedFollowUp(all, orig); ok {
					out = append(out, Made{
						Address: tickets.Address{Project: project, Epic: e.Name, ID: t.Identifier},
						Ticket:  t, Origin: orig, FollowUp: f,
					})
				}
			}
		}
	}
	return out
}

// MadeIn is MadeFrom for the project at projectDir, read from disk. An
// unreadable store has none.
func MadeIn(projectDir string) []Made {
	project := tickets.ProjectName(projectDir)
	live, err := tickets.LoadResolved(project, projectDir)
	if err != nil {
		return nil
	}
	archived, err := tickets.LoadArchived(projectDir)
	if err != nil {
		return nil
	}
	pf, _ := config.ReadProjectFile(projectDir)
	return MadeFrom(project, live, archived, pf.Repo == nil || (pf.VCS != nil && *pf.VCS == config.VCSNone))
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
