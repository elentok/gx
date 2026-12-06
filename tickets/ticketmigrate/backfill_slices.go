package ticketmigrate

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slices"
)

// BackfillSlices gives every `kind: map` Design that has an impl epic its
// `slices:` list: one entry, the existing impl epic and today's branch (the
// Design's branch plus -impl). The impl epic is looked up in the same list as
// its Design, live or archived. A Design with a list, a Design without an impl
// epic and aged-out epics are left alone, so a rerun writes nothing.
func BackfillSlices(root string) ([]tickets.MigrationChange, error) {
	live, err := tickets.Load(root)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(root)
	if err != nil {
		return nil, err
	}
	var changes []tickets.MigrationChange
	for _, epics := range [][]tickets.Epic{live, archived} {
		names := map[string]bool{}
		for _, e := range epics {
			names[e.Name] = true
		}
		for _, design := range epics {
			impl := frozenImplName(design.Name)
			if !design.IsMap || len(design.Slices) > 0 || !names[impl] {
				continue
			}
			entry := slices.Entry{Epic: impl, Branch: slices.FirstBranch(design.Branch())}
			if err := slices.AppendInner(design.Path, 0, entry); err != nil {
				return changes, err
			}
			changes = append(changes, tickets.MigrationChange{
				Path:  filepath.Join(design.Path, "ticket.md"),
				Notes: []string{"slices list filled with " + impl},
			})
		}
	}
	return changes, nil
}
