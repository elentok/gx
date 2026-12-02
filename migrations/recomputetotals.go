package migrations

import (
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// conversationDir is where e's project keeps its conversation records, empty
// for a root that is not a store project and so has none.
func conversationDir(e Env) (string, error) {
	if _, err := config.ReadProjectFile(e.LookupRoot); err != nil {
		return "", nil
	}
	return conversations.DirIn(e.Dirs)
}

// recomputeEpicTotals runs ticketmigrate.RecomputeEpicTotals for the project
// at e.Root.
func recomputeEpicTotals(e Env) ([]tickets.MigrationChange, error) {
	convos, err := conversationDir(e)
	if err != nil {
		return nil, err
	}
	return ticketmigrate.RecomputeEpicTotals(ticketmigrate.RecomputeEpicInput{
		Root:            e.Root,
		Project:         tickets.ProjectName(e.LookupRoot),
		ConversationDir: convos,
	})
}

// recomputeSessionTotals runs ticketmigrate.RecomputeSessionTotals for the
// project at e.Root.
func recomputeSessionTotals(e Env) ([]tickets.MigrationChange, error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	convos, err := conversationDir(e)
	if err != nil {
		return nil, err
	}
	find := e.Pass.transcripts(home).Find
	return ticketmigrate.RecomputeSessionTotals(ticketmigrate.RecomputeInput{
		Root:             e.Root,
		Project:          tickets.ProjectName(e.LookupRoot),
		ConversationDir:  convos,
		DryRun:           e.DryRun,
		Totals:           func(ids []string) (int64, float64, error) { return metrics.SessionIDsTotals(find, ids) },
		ConflictSessions: conflictSessionsUnder(e.LookupRoot),
	})
}
