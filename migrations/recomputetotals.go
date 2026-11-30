package migrations

import (
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// recomputeSessionTotals runs ticketmigrate.RecomputeSessionTotals for the
// project at e.Root. A root that is not a store project has no conversations.
func recomputeSessionTotals(e Env) ([]tickets.MigrationChange, error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	var convos string
	if _, err := config.ReadProjectFile(e.LookupRoot); err == nil {
		if convos, err = conversations.DirIn(e.Dirs); err != nil {
			return nil, err
		}
	}
	return ticketmigrate.RecomputeSessionTotals(ticketmigrate.RecomputeInput{
		Root:             e.Root,
		Project:          tickets.ProjectName(e.LookupRoot),
		ConversationDir:  convos,
		DryRun:           e.DryRun,
		Totals:           func(ids []string) (int64, float64, error) { return metrics.SessionIDsTotals(home, ids) },
		ConflictSessions: conflictSessionsUnder(e.LookupRoot),
	})
}
