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
	in, err := recomputeInput(e)
	if err != nil {
		return nil, err
	}
	return ticketmigrate.RecomputeSessionTotals(in)
}

// repriceClaudeCosts reprices the project's saved costs, then its share of the
// daily spend history. The run holds the project migration lock, so the ledger
// lock comes second.
func repriceClaudeCosts(e Env) ([]tickets.MigrationChange, error) {
	in, err := recomputeInput(e)
	if err != nil {
		return nil, err
	}
	changes, err := ticketmigrate.RepriceTotals(in)
	if err != nil {
		return changes, err
	}
	ledger, err := repriceLedger(e)
	return append(changes, ledger...), err
}

// recomputeInput is what both repairs of saved session totals read.
func recomputeInput(e Env) (ticketmigrate.RecomputeInput, error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return ticketmigrate.RecomputeInput{}, err
	}
	convos, err := conversationDir(e)
	if err != nil {
		return ticketmigrate.RecomputeInput{}, err
	}
	find := e.Pass.transcripts(home).Find
	return ticketmigrate.RecomputeInput{
		Root:             e.Root,
		Project:          tickets.ProjectName(e.LookupRoot),
		ConversationDir:  convos,
		DryRun:           e.DryRun,
		Totals:           func(ids []string) (int64, float64, error) { return metrics.SessionIDsTotals(find, ids) },
		ConflictSessions: conflictSessionsUnder(e.LookupRoot),
	}, nil
}
