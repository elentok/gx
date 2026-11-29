package ticketdetail

import (
	"slices"
	"strings"

	"github.com/elentok/gx/server/epics"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/tickets"
)

func (s *Details) detailStats(ref queue.TicketRef) *wire.DetailStats {
	t := ref.Ticket
	st := &wire.DetailStats{Elapsed: t.ElapsedTime, Cost: t.ActualCost, HadCodex: t.HadCodex, ContextWindow: t.ActualContextWindow}
	if at, ok := s.Runs.StartedAtOf(ref.Addr.String()); ok && ref.Epic.RenderedStatus(t) == tickets.StatusClaimed {
		st.ClaimedAt = at
		st.LaunchStep = epics.LaunchStep(s.Runs, ref.Addr.String())
		st.HolderUnreachable = s.Runs.HolderUnreachableOf(ref.Addr.String())
	}
	return st
}

// relatedTickets lists one entry per blocked_by token, then the parent, then
// each fork child.
func relatedTickets(ref queue.TicketRef, epics []tickets.Epic) []wire.RelatedTicket {
	own := func(t tickets.Ticket, relation string) wire.RelatedTicket {
		addr := tickets.Address{Project: ref.Addr.Project, Epic: ref.Addr.Epic, ID: t.DisplayNumber()}
		return wire.RelatedTicket{Relation: relation, Address: addr.String(), Linkable: true, Title: t.Title, Status: ref.Epic.RenderedStatus(t).Word()}
	}
	related := []wire.RelatedTicket{}
	for _, token := range ref.Ticket.BlockedBy {
		related = append(related, blockerEntry(ref, epics, token))
	}
	if ref.Ticket.Parent != nil {
		if p, ok := findInEpic(ref.Epic, *ref.Ticket.Parent); ok {
			related = append(related, own(p, wire.RelationParent))
		}
	}
	for _, t := range ref.Epic.Tickets {
		if t.Parent != nil && sameTicketID(*t.Parent, ref.Ticket.DisplayNumber()) {
			related = append(related, own(t, wire.RelationFork))
		}
	}
	return related
}

// blockerEntry resolves one blocked_by token: bare ("04", "04a"), qualified
// ("epic/06") or a whole epic ("epic"). A whole epic reads done once it has
// merged and open before.
func blockerEntry(ref queue.TicketRef, epics []tickets.Epic, token string) wire.RelatedTicket {
	entry := wire.RelatedTicket{Relation: wire.RelationBlocker, Address: token, Status: tickets.StatusError.Word()}
	epic, id := ref.Epic, token
	if tickets.IsWholeEpicRef(token) {
		name := epicNameOf(token)
		for _, e := range epics {
			if e.Name == name {
				entry.Address = queue.RootRef{Project: ref.Addr.Project, Epic: name}.String()
				entry.Linkable = true
				entry.Title, entry.Status = e.Name, tickets.StatusOpen.Word()
				if !e.MergedAt.IsZero() {
					entry.Status = tickets.StatusDone.Word()
				}
			}
		}
		return entry
	}
	if name, rest, ok := strings.Cut(token, "/"); ok {
		id = rest
		i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == epicNameOf(name) })
		if i < 0 {
			return agedOutEntry(ref, entry, token)
		}
		epic = epics[i]
	}
	t, ok := findInEpic(epic, id)
	if !ok {
		return agedOutEntry(ref, entry, token)
	}
	entry.Address = tickets.Address{Project: ref.Addr.Project, Epic: epic.Name, ID: t.DisplayNumber()}.String()
	entry.Linkable = true
	entry.Title, entry.Status = t.Title, epic.RenderedStatus(t).Word()
	return entry
}

// agedOutEntry fills entry from the aged-out one-off token names, if any.
func agedOutEntry(ref queue.TicketRef, entry wire.RelatedTicket, token string) wire.RelatedTicket {
	a, ok := ref.Epic.AgedOutBlocker(token)
	if !ok {
		return entry
	}
	entry.Address = tickets.Address{Project: ref.Addr.Project, Epic: a.Source, ID: a.Ticket.DisplayNumber()}.String()
	entry.Linkable = true
	// No epic's overlay applies: ref.Epic may reuse the ticket's id.
	entry.Title, entry.Status = a.Ticket.Title, a.Ticket.RawStatus().Word()
	return entry
}

// epicNameOf drops the optional "project:" prefix of an epic token.
func epicNameOf(token string) string {
	if _, name, ok := strings.Cut(token, ":"); ok {
		return name
	}
	return token
}

func findInEpic(e tickets.Epic, id string) (tickets.Ticket, bool) {
	for _, t := range e.Tickets {
		if sameTicketID(t.DisplayNumber(), id) {
			return t, true
		}
	}
	return tickets.Ticket{}, false
}

// sameTicketID compares ids ignoring zero-padding and case, so a token "4a"
// finds "04a".
func sameTicketID(a, b string) bool {
	norm := func(s string) string { return strings.ToLower(strings.TrimLeft(s, "0")) }
	return norm(a) == norm(b)
}
