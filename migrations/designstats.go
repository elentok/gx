package migrations

import (
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

// designMeasure is the measure both Design backfills use: the Claude
// transcripts of the project at e.Root.
func designMeasure(e Env) (func(mapName, mapDir string) (schema.DesignStats, error), error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	records, err := conversations.DirIn(e.Dirs)
	if err != nil {
		return nil, err
	}
	// Codex stays unset: past Designs are filled from Claude transcripts only.
	scanner := e.Pass.designScanner(designstats.Homes{Claude: home, Conversations: records})
	project := tickets.ProjectName(e.LookupRoot)
	return func(mapName, mapDir string) (schema.DesignStats, error) {
		return scanner.Measure(project, mapName, mapDir)
	}, nil
}

// backfillDesignGrilling runs ticketmigrate.BackfillDesignGrilling for the
// project at e.Root.
func backfillDesignGrilling(e Env) ([]tickets.MigrationChange, error) {
	measure, err := designMeasure(e)
	if err != nil {
		return nil, err
	}
	return ticketmigrate.BackfillDesignGrilling(e.Root, measure)
}

// backfillDesignModels runs ticketmigrate.BackfillDesignModels for the project
// at e.Root.
func backfillDesignModels(e Env) ([]tickets.MigrationChange, error) {
	measure, err := designMeasure(e)
	if err != nil {
		return nil, err
	}
	return ticketmigrate.BackfillDesignModels(e.Root, measure)
}

// backfillTicketModels runs ticketmigrate.BackfillTicketModels for the project
// at e.Root, finding each session's Claude transcript by id.
func backfillTicketModels(e Env) ([]tickets.MigrationChange, error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	find := e.Pass.transcripts(home).Find
	return ticketmigrate.BackfillTicketModels(e.Root, func(ids []string) (schema.ModelCosts, error) {
		return metrics.SessionIDsModels(find, ids)
	})
}

// backfillDesignStats runs ticketmigrate.BackfillDesignStats for the project
// at e.Root.
func backfillDesignStats(e Env) ([]tickets.MigrationChange, error) {
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	records, err := conversations.DirIn(e.Dirs)
	if err != nil {
		return nil, err
	}
	// Codex stays unset: past Designs are filled from Claude transcripts only.
	scanner := e.Pass.designScanner(designstats.Homes{Claude: home, Conversations: records})
	project := tickets.ProjectName(e.LookupRoot)
	measure := func(mapName, mapDir string) (schema.DesignStats, error) {
		return scanner.Measure(project, mapName, mapDir)
	}
	find := e.Pass.transcripts(home).Find
	totals := func(ids []string) (int64, float64, error) { return metrics.SessionIDsTotals(find, ids) }
	return ticketmigrate.BackfillDesignStats(e.Root, measure, totals)
}
