package ticketspublish

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// foundTicket is where a written entry's ticket is now.
type foundTicket struct {
	ID, Address, Path, Status string
	// InEpic reports that it is still in the epic being published into.
	InEpic bool
}

// ref is what a {{slug}} naming the ticket renders as.
func (f foundTicket) ref() string {
	if f.InEpic {
		return f.ID
	}
	return f.Address
}

// entryGroups splits the manifest's entries by the publish record. An entry in
// neither map is missing, and is the only kind publish checks and writes.
type entryGroups struct {
	written map[string]foundTicket
	// deleted entries count as written; the value is the address publish gave.
	deleted map[string]string
}

func (g entryGroups) missing(slug string) bool {
	_, written := g.written[slug]
	_, deleted := g.deleted[slug]
	return !written && !deleted
}

// done is the slugs of the entries that are not missing.
func (g entryGroups) done() map[string]bool {
	out := map[string]bool{}
	for slug := range g.written {
		out[slug] = true
	}
	for slug := range g.deleted {
		out[slug] = true
	}
	return out
}

// missingEntries are the missing entries, with each blocker that is a written
// entry replaced by its ticket's ID.
func (g entryGroups) missingEntries(entries []ticketspec.ManifestEntry) []ticketspec.ManifestEntry {
	var out []ticketspec.ManifestEntry
	for _, e := range entries {
		if !g.missing(e.Slug) {
			continue
		}
		e.BlockedBy = slices.Clone(e.BlockedBy)
		for i, ref := range e.BlockedBy {
			if f, ok := g.written[ref]; ok {
				e.BlockedBy[i] = f.ID
			}
		}
		out = append(out, e)
	}
	return out
}

// refusals names each missing entry that cannot point at the entry it names:
// its ticket was deleted, or it blocks from another epic.
func (g entryGroups) refusals(entries []ticketspec.ManifestEntry) error {
	var errs []error
	for _, e := range entries {
		if !g.missing(e.Slug) {
			continue
		}
		for _, ref := range e.BlockedBy {
			if f, ok := g.written[ref]; ok && !f.InEpic {
				errs = append(errs, fmt.Errorf("%s: blocked_by names %s, whose ticket is now %s; a ticket cannot block across epics", e.Slug, ref, f.Address))
			}
		}
		for _, ref := range slices.Concat(e.BlockedBy, ticketspec.BodyRefs(e.Body)) {
			if address, ok := g.deleted[ref]; ok {
				errs = append(errs, fmt.Errorf("%s: names %s, whose ticket %s was deleted", e.Slug, ref, address))
			}
		}
	}
	return errors.Join(errs...)
}

// sortEntries looks up each entry's recorded ticket. epics are the "project:epic"
// keys this run writes into; target is the one at epicPath.
func sortEntries(record ticketspec.Published, epics []string, projectDir, epicPath string, target tickets.Epic, entries []ticketspec.ManifestEntry) (entryGroups, error) {
	g := entryGroups{written: map[string]foundTicket{}, deleted: map[string]string{}}
	var elsewhere []tickets.Ticket
	loaded := false
	for _, e := range entries {
		row := record.Row(e.Slug, epics...)
		if row == nil {
			continue
		}
		// Never by ID alone: a deleted ticket's ID goes to the next new one.
		matches := func(t tickets.Ticket) bool {
			if !t.CreatedAt.Equal(row.CreatedAt) {
				return false
			}
			// ParseTicketFilename gives a humanized title, not the slug.
			return filepath.Base(t.Path) == t.Identifier+"-"+row.Slug+".md" || slices.Contains(t.OriginalAddress, row.Address())
		}
		all := target.Tickets
		i := slices.IndexFunc(all, matches)
		if i < 0 {
			if !loaded {
				var err error
				if elsewhere, err = projectTickets(projectDir); err != nil {
					return g, err
				}
				loaded = true
			}
			all = elsewhere
			i = slices.IndexFunc(all, matches)
		}
		if i < 0 {
			if row.State != ticketspec.PublishedPlanned {
				g.deleted[e.Slug] = row.Address()
			}
			continue
		}
		t := all[i]
		address, ok := tickets.AddressOfPath(t.Path, t.Identifier)
		if !ok {
			return g, fmt.Errorf("no address for ticket %s", t.Path)
		}
		g.written[e.Slug] = foundTicket{ID: t.Identifier, Address: address.String(), Path: t.Path, Status: t.Status, InEpic: filepath.Dir(filepath.Dir(t.Path)) == filepath.Clean(epicPath)}
	}
	return g, nil
}

// projectTickets is every ticket of the project: live, archived and aged out.
func projectTickets(projectDir string) ([]tickets.Ticket, error) {
	live, err := tickets.Load(projectDir)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(projectDir)
	if err != nil {
		return nil, err
	}
	aged, err := tickets.ListAgedOut(projectDir)
	if err != nil {
		return nil, err
	}
	var out []tickets.Ticket
	for _, epic := range slices.Concat(live, archived) {
		out = append(out, epic.Tickets...)
	}
	for _, a := range aged {
		out = append(out, a.Ticket)
	}
	return out, nil
}
