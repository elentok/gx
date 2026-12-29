package tickets

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// ArchivedOneOffsEpic is where finished one-offs are moved; the move records
// the old address in the ticket's Resolution as "- original: <address>".
const ArchivedOneOffsEpic = "one-offs-archived"

// OneOffsEpic is where one-offs are submitted.
const OneOffsEpic = "one-offs"

// OriginalLine is the Resolution line recording the address a ticket was moved
// from, without a trailing newline. NamesOriginal is its matcher.
func OriginalLine(addr Address) string {
	return schema.OriginalPrefix + addr.String()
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
		if addr, ok := strings.CutPrefix(strings.TrimSpace(line), schema.OriginalPrefix); ok {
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

// LoadOneOffs loads the project's one-offs epic and its archive, and no other
// epic, so the cross-epic ListedBranch is not set. A missing epic comes back as
// the zero Epic.
func LoadOneOffs(projectDir string) (live, archived Epic, err error) {
	for name, epic := range map[string]*Epic{OneOffsEpic: &live, ArchivedOneOffsEpic: &archived} {
		info, err := os.Stat(filepath.Join(projectDir, name))
		if err != nil && !os.IsNotExist(err) {
			return Epic{}, Epic{}, err
		}
		if err == nil && info.IsDir() {
			*epic = LoadEpic(projectDir, name)
		}
	}
	return live, archived, nil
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
	// Archived is a ticket of an epic under .archive.
	Archived bool
	// Others labels the further holders of the asked address.
	Others []string
}

// FollowedRefusal refuses a write that asked led to l: an archived ticket, or
// one now under another address. It is nil for an aged-out ticket, which
// RefuseAgedOut covers, and for a one-off address, whose writes follow the move.
func (l Location) FollowedRefusal(asked Address) *AddressError {
	if l.AgedOut || asked.Epic == OneOffsEpic || asked.Epic == ArchivedOneOffsEpic {
		return nil
	}
	if l.Archived {
		return &AddressError{Code: CodeOldAddress, Msg: l.Addr.String() + " is in an archived epic; it is read-only"}
	}
	if l.Addr != asked {
		return &AddressError{Code: CodeOldAddress, Msg: fmt.Sprintf("%s is an old address; the ticket is now %s", asked, l.Addr)}
	}
	return nil
}

// ArchivedEpicRefusal refuses a write to the archived epic the caller named name.
func ArchivedEpicRefusal(name string) *AddressError {
	return &AddressError{Code: CodeOldAddress, Msg: name + " is an archived epic; it is read-only"}
}

func (l Location) live() bool {
	return !l.Archived && !l.AgedOut && !strings.HasSuffix(l.Addr.Epic, "-archived")
}

func (l Location) label() string {
	switch {
	case l.Archived:
		return l.Addr.String() + " (in .archive)"
	case l.AgedOut:
		return l.Addr.String() + " (aged out)"
	}
	return l.Addr.String()
}

// Locate is the one resolution order of a ticket address over epics, the loaded
// epics of projectDir. A ticket currently at addr wins: loaded, then aged out.
// Otherwise the holders are the ticket at addr under .archive and every ticket
// first created under addr, loaded, under .archive or aged out; one holder, or
// the only live one among several, wins. No holder is CodeUnknownTicket; no
// single winner is CodeAmbiguousOriginal. A one-off address is searched only in
// one-offs-archived and aged out.
func Locate(project, projectDir string, epics []Epic, addr Address) (Location, error) {
	return LocateWith(project, projectDir, epics, addr, func() ([]Epic, error) {
		return LoadArchivedResolved(project, projectDir, epics)
	})
}

// LocateWith is Locate with the project's archive from archived, which it calls
// only when the resolution needs it, so a caller of many addresses can load the
// archive once.
func LocateWith(project, projectDir string, epics []Epic, addr Address, archived func() ([]Epic, error)) (Location, error) {
	isCurrent := func(e Epic, t Ticket) bool { return e.Name == addr.Epic && t.Identifier == addr.ID }
	isOld := func(e Epic, t Ticket) bool {
		return (addr.Epic != OneOffsEpic || e.Name == ArchivedOneOffsEpic) && IsOriginal(t, addr)
	}
	current := holders(project, epics, isCurrent)
	// Only a follow-up address is reused by another ticket once it is closed, so
	// other current matches spare the read of the archive.
	if len(current) > 0 && addr.Epic != FollowUpsEpic {
		current[0].Others = otherLabels(current[0], holders(project, epics, isOld))
		return current[0], nil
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
	if at := withAddress(aged, addr.Epic, addr.ID); len(current) == 0 && len(at) > 0 {
		return agedAt(at[0]), nil
	}

	var archive []Epic
	if addr.Epic != OneOffsEpic {
		if archive, err = archived(); err != nil {
			return Location{}, err
		}
	}
	inArchive := func(match func(Epic, Ticket) bool) []Location {
		out := holders(project, archive, match)
		for i := range out {
			out[i].Archived = true
		}
		return out
	}
	old := append(holders(project, epics, isOld), inArchive(isOld)...)
	for _, a := range withOriginal(aged, addr) {
		old = append(old, agedAt(a))
	}
	found := inArchive(isCurrent)
	for _, l := range old {
		// A ticket can name its own current address as an original.
		if !slices.ContainsFunc(found, func(f Location) bool { return f.Ticket.Path == l.Ticket.Path }) {
			found = append(found, l)
		}
	}
	if len(current) > 0 {
		current[0].Others = otherLabels(current[0], found)
		return current[0], nil
	}
	switch len(found) {
	case 0:
		return Location{}, &AddressError{Code: CodeUnknownTicket, Msg: fmt.Sprintf("no ticket %s", addr)}
	case 1:
		return found[0], nil
	}
	live := slices.DeleteFunc(slices.Clone(found), func(l Location) bool { return !l.live() })
	if len(live) == 1 {
		live[0].Others = otherLabels(live[0], found)
		return live[0], nil
	}
	return Location{}, &AddressError{Code: CodeAmbiguousOriginal, Msg: fmt.Sprintf("%s was the address of several tickets: %s",
		addr, strings.Join(otherLabels(Location{}, found), ", "))}
}

// holders is the tickets of epics that match, each under its current address.
func holders(project string, epics []Epic, match func(Epic, Ticket) bool) []Location {
	var out []Location
	for _, e := range epics {
		for _, t := range e.Tickets {
			if match(e, t) {
				out = append(out, Location{Addr: Address{Project: project, Epic: e.Name, ID: t.Identifier}, Ticket: t, Epic: e})
			}
		}
	}
	return out
}

// otherLabels labels the locations of all that are not won's ticket.
func otherLabels(won Location, all []Location) []string {
	var out []string
	for _, l := range all {
		if l.Ticket.Path != won.Ticket.Path {
			out = append(out, l.label())
		}
	}
	return out
}
