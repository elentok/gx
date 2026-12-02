package migrations

import (
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/designstats"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmigrate"
)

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
	measure := func(mapName, mapDir string) (ticketmigrate.DesignNumbers, error) {
		s, err := scanner.Measure(project, mapName, mapDir)
		if err != nil {
			return ticketmigrate.DesignNumbers{}, err
		}
		return ticketmigrate.DesignNumbers{
			Timed: s.Timed,
			Steps: schema.DesignStepStats{
				Spec:          (*schema.DesignStepStat)(s.Spec),
				ClaimCheck:    (*schema.DesignStepStat)(s.ClaimCheck),
				Review:        (*schema.DesignStepStat)(s.Review),
				TicketWriting: (*schema.DesignStepStat)(s.Writing),
			},
			Writers: s.Writers,
			Faults:  s.Faults,
		}, nil
	}
	find := e.Pass.transcripts(home).Find
	totals := func(ids []string) (int64, float64, error) { return metrics.SessionIDsTotals(find, ids) }
	return ticketmigrate.BackfillDesignStats(e.Root, measure, totals)
}
