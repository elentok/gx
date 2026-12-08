package ticketmigrate

import (
	"path/filepath"
	stdslices "slices"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/slices"
)

// BackfillSliceNeeds records, in every split Design, live or archived, each
// Slice as needing all the earlier ones. A Design published with needs is left
// alone: one of its entries or of its draft manifest records has `needs`. The
// manifest counts because Slices that need nothing leave no key in the list, so
// a rerun would else add needs nobody confirmed.
func BackfillSliceNeeds(root string) ([]tickets.MigrationChange, error) {
	live, err := tickets.Load(root)
	if err != nil {
		return nil, err
	}
	archived, err := tickets.LoadArchived(root)
	if err != nil {
		return nil, err
	}
	var changes []tickets.MigrationChange
	for _, design := range stdslices.Concat(live, archived) {
		hasNeeds := stdslices.ContainsFunc(design.Slices, func(e slices.Entry) bool { return e.Needs != nil })
		if !design.IsMap || len(design.Slices) < 2 || hasNeeds || slices.ManifestRecordsNeeds(design.Path) {
			continue
		}
		if err := slices.NeedAllEarlierInner(design.Path); err != nil {
			return changes, err
		}
		changes = append(changes, tickets.MigrationChange{
			Path:  filepath.Join(design.Path, "ticket.md"),
			Notes: []string{"each Slice now needs the earlier ones"},
		})
	}
	return changes, nil
}
