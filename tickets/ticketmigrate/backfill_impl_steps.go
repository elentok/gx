package ticketmigrate

import (
	"path/filepath"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/epicstats"
)

// BackfillImplSteps stamps impl_step_stats on every merged loop epic of the
// project at root that lacks it, from its tickets' stamps. Stamping never
// overwrites, so a rerun changes nothing.
func BackfillImplSteps(root string) ([]tickets.MigrationChange, error) {
	return backfillEpics(root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		if !epic.HasTicketMD || epic.MergedAt.IsZero() || !epic.ImplStepStats.IsZero() {
			return nil, nil
		}
		steps := epicstats.SumEpic(*epic).Steps
		if steps.IsZero() {
			return nil, nil
		}
		if err := epicstamp.StampEpicFieldsInner(epic.Path, map[string]any{"impl_step_stats": steps}); err != nil {
			return nil, err
		}
		return []tickets.MigrationChange{{Path: filepath.Join(epic.Path, "ticket.md"), Notes: []string{"impl_step_stats backfilled from ticket stamps"}}}, nil
	})
}
