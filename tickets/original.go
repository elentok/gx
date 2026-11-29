package tickets

import (
	"fmt"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// ArchivedOneOffsEpic is where finished one-offs are moved; the move records
// the old address in the ticket's Resolution as "- original: <address>".
const ArchivedOneOffsEpic = "one-offs-archived"

// OneOffsEpic is where one-offs are submitted.
const OneOffsEpic = "one-offs"

const originalPrefix = "- original: "

// OriginalLine is the Resolution line recording the address a ticket was moved
// from, without a trailing newline. NamesOriginal is its matcher.
func OriginalLine(addr Address) string {
	return originalPrefix + addr.String()
}

// NamesOriginal reports whether a ticket body's Resolution records addr as its
// original address.
func NamesOriginal(body string, addr Address) bool {
	return schema.ResolutionHasLine(body, OriginalLine(addr))
}

// IsOriginal reports whether t was first created under addr: its
// original_address frontmatter field, or, for a ticket from before the field,
// the Resolution line a move left behind.
func IsOriginal(t Ticket, addr Address) bool {
	if len(t.OriginalAddress) > 0 {
		return t.OriginalAddress.Has(addr.String())
	}
	return NamesOriginal(t.Body, addr)
}

// NamedAddresses is every address t records as an earlier one of its own: the
// original_address field and the "- original:" Resolution lines of its moves.
func NamedAddresses(t Ticket) []string {
	out := slices.Clone([]string(t.OriginalAddress))
	for line := range strings.SplitSeq(schema.Section(t.Body, "Resolution"), "\n") {
		if addr, ok := strings.CutPrefix(strings.TrimSpace(line), originalPrefix); ok {
			out = append(out, addr)
		}
	}
	return out
}

// IsPromoted reports whether a closed follow-up's Resolution gives "promoted"
// as its reason.
func IsPromoted(t Ticket) bool {
	return schema.ResolutionHasLine(t.Body, "- reason: promoted")
}

// HasTicket reports whether epics hold a ticket at addr.
func HasTicket(epics []Epic, addr Address) bool {
	for _, e := range epics {
		if e.Name != addr.Epic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Identifier == addr.ID {
				return true
			}
		}
	}
	return false
}

// IsTerminalStatus reports whether a raw ticket status is done or cancelled.
func IsTerminalStatus(status string) bool {
	return status == string(schema.StatusDone) || status == string(schema.StatusCancelled)
}

// LoadOneOffs loads the project's one-offs epic and its archive. A missing epic
// comes back as the zero Epic.
func LoadOneOffs(projectDir string) (live, archived Epic, err error) {
	epics, err := Load(projectDir)
	if err != nil {
		return Epic{}, Epic{}, err
	}
	for _, e := range epics {
		switch e.Name {
		case OneOffsEpic:
			live = e
		case ArchivedOneOffsEpic:
			archived = e
		}
	}
	return live, archived, nil
}

// archivedFrom is the tickets of the archive epic whose Resolution names addr
// as their original.
func archivedFrom(archive Epic, addr Address) []Ticket {
	return slices.DeleteFunc(slices.Clone(archive.Tickets), func(t Ticket) bool { return !IsOriginal(t, addr) })
}

// FindOriginal is Locate for a caller with the store dir alone, so a client
// needs no server. It answers with the ticket's current address.
func FindOriginal(project, projectDir string, addr Address) (Address, Ticket, error) {
	epics, err := Load(projectDir)
	if err != nil {
		return Address{}, Ticket{}, err
	}
	at, err := Locate(project, projectDir, epics, addr)
	return at.Addr, at.Ticket, err
}

// Location is the ticket an address led to, under its current address.
type Location struct {
	Addr   Address
	Ticket Ticket
	// Epic holds the ticket. For an aged-out one it holds the source epic's live
	// and aged-out tickets, so parent, fork and blocker links resolve.
	Epic    Epic
	AgedOut bool
}

// Locate is the one resolution order of a ticket address over epics, the loaded
// epics of projectDir: a loaded ticket, then an aged-out one at that current
// address, then the one ticket first created under addr, in one-offs-archived
// or aged out. No match is CodeUnknownTicket; several old-address matches are
// CodeAmbiguousOriginal.
func Locate(project, projectDir string, epics []Epic, addr Address) (Location, error) {
	for _, e := range epics {
		if e.Name != addr.Epic {
			continue
		}
		for _, t := range e.Tickets {
			if t.Identifier == addr.ID {
				return Location{Addr: addr, Ticket: t, Epic: e}, nil
			}
		}
	}
	aged, err := ListAgedOut(projectDir)
	if err != nil {
		return Location{}, err
	}
	agedAt := func(a AgedOutTicket) Location {
		return Location{
			Addr:   Address{Project: project, Epic: a.Source, ID: a.Ticket.Identifier},
			Ticket: a.Ticket, Epic: agedEpic(projectDir, epics, aged, a.Source), AgedOut: true,
		}
	}
	if current := withAddress(aged, addr.Epic, addr.ID); len(current) > 0 {
		return agedAt(current[0]), nil
	}
	var found []Location
	for _, e := range epics {
		if e.Name != ArchivedOneOffsEpic {
			continue
		}
		for _, t := range archivedFrom(e, addr) {
			found = append(found, Location{Addr: Address{Project: project, Epic: e.Name, ID: t.Identifier}, Ticket: t, Epic: e})
		}
	}
	for _, a := range withOriginal(aged, addr) {
		found = append(found, agedAt(a))
	}
	switch len(found) {
	case 0:
		return Location{}, &AddressError{Code: CodeUnknownTicket, Msg: fmt.Sprintf("no ticket %s", addr)}
	case 1:
		return found[0], nil
	}
	return Location{}, &AddressError{Code: CodeAmbiguousOriginal, Msg: fmt.Sprintf("%d archived tickets name %s as their original", len(found), addr)}
}
