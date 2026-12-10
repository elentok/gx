package ticketmigrate

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/epicstats"
	"github.com/elentok/gx/tickets/schema"
)

// BackfillTicketModels stamps model_costs on every done ticket under root that
// has a stamped cost, sessions and no split yet. models splits the sessions'
// cost by model and fails with ErrUnreadable unless every transcript can be
// read; such a ticket stays as it is and is reported as skipped. The saved
// cost is never changed, and a rerun changes nothing.
func BackfillTicketModels(root string, models func(ids []string) (schema.ModelCosts, error)) ([]tickets.MigrationChange, error) {
	return backfillEpics(root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		var changes []tickets.MigrationChange
		for i := range epic.Tickets {
			t := &epic.Tickets[i]
			if !t.IsDone() || t.TotalTokens == nil || t.ModelCosts != nil {
				continue
			}
			st, err := schema.ParseTicket(t.FilePath())
			if err != nil {
				return changes, err
			}
			if len(st.SessionIDs) == 0 {
				continue
			}
			split, err := models(st.SessionIDs)
			if errors.Is(err, ErrUnreadable) {
				changes = append(changes, tickets.MigrationChange{Path: t.FilePath(), Notes: []string{"skipped: unreadable transcript"}})
				continue
			}
			if err != nil {
				return changes, fmt.Errorf("models of %s: %w", t.FilePath(), err)
			}
			if len(split) == 0 {
				continue
			}
			if err := schema.UpdateTicketInner(t.FilePath(), func(st *schema.Ticket) { st.ModelCosts = split }); err != nil {
				return changes, err
			}
			t.ModelCosts = split
			changes = append(changes, tickets.MigrationChange{Path: t.FilePath(), Notes: []string{"model costs backfilled from transcripts"}})
		}
		return changes, nil
	})
}

// BackfillImplStepModels adds each part's model split to the saved
// impl_step_stats of every loop epic under root that has none, summed from its
// tickets' model_costs. The saved time, cost and tokens stay as they are.
func BackfillImplStepModels(root string) ([]tickets.MigrationChange, error) {
	return backfillEpics(root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		saved := epic.ImplStepStats
		if !epic.HasTicketMD || saved.IsZero() || saved.HasModels() {
			return nil, nil
		}
		next, ok := withImplModels(saved, epicstats.SumEpic(*epic).Steps)
		if !ok {
			return nil, nil
		}
		if err := epicstamp.OverwriteEpicFieldsInner(epic.Path, map[string]any{"impl_step_stats": next}); err != nil {
			return nil, err
		}
		return []tickets.MigrationChange{{Path: filepath.Join(epic.Path, "ticket.md"), Notes: []string{"impl_step_stats models backfilled from ticket stamps"}}}, nil
	})
}

// withImplModels is saved with the models of each part that summed has; ok is
// false when it adds none.
func withImplModels(saved, summed schema.ImplStepStats) (schema.ImplStepStats, bool) {
	next := saved
	added := false
	dsts, srcs := next.Parts(), summed.Parts()
	for i, dst := range dsts {
		src := *srcs[i]
		if *dst == nil || src == nil || len(src.Models) == 0 {
			continue
		}
		part := **dst
		part.Models = src.Models
		*dst = &part
		added = true
	}
	return next, added
}

// BackfillDesignModels adds the measured model split to each saved step of the
// past Designs under root that have none. The saved time, cost and tokens stay
// as they are; a step the measure did not find keeps no split.
func BackfillDesignModels(
	root string,
	measure func(mapName, mapDir string) (schema.DesignStats, error),
) ([]tickets.MigrationChange, error) {
	var changes []tickets.MigrationChange
	_, err := forEachEpic(root, func(e *tickets.Epic) ([]tickets.MigrationChange, error) {
		if !e.IsMap || e.DesignStepStats == nil || designHasModels(*e.DesignStepStats) {
			return nil, nil
		}
		numbers, err := measure(e.Name, e.Path)
		if err != nil {
			return nil, fmt.Errorf("measuring %s: %w", e.Path, err)
		}
		next, ok := withDesignModels(*e.DesignStepStats, numbers.Steps)
		if !ok {
			return nil, nil
		}
		if err := epicstamp.OverwriteEpicFieldsInner(e.Path, map[string]any{"design_step_stats": next}); err != nil {
			return nil, err
		}
		changes = append(changes, tickets.MigrationChange{
			Path:  filepath.Join(e.Path, "ticket.md"),
			Notes: []string{"Design step models backfilled"},
		})
		return nil, nil
	})
	return changes, err
}

func designSteps(s *schema.DesignStepStats) []**schema.DesignStepStat {
	return []**schema.DesignStepStat{
		&s.Chart, &s.Tickets, &s.SpecGrilling, &s.FindingsGrilling,
		&s.Spec, &s.ClaimCheck, &s.Review, &s.TicketWriting,
	}
}

func designHasModels(s schema.DesignStepStats) bool {
	for _, p := range designSteps(&s) {
		if *p != nil && len((*p).Models) > 0 {
			return true
		}
	}
	for _, t := range s.TicketTypes {
		if len(t.Models) > 0 {
			return true
		}
	}
	return false
}

// withDesignModels is saved with the models of each step measured has; ok is
// false when it adds none.
func withDesignModels(saved, measured schema.DesignStepStats) (schema.DesignStepStats, bool) {
	next := saved
	added := false
	add := func(dst **schema.DesignStepStat, src *schema.DesignStepStat) {
		if *dst == nil || src == nil || len(src.Models) == 0 {
			return
		}
		step := **dst
		step.Models = src.Models
		*dst = &step
		added = true
	}
	dsts, srcs := designSteps(&next), designSteps(&measured)
	for i := range dsts {
		add(dsts[i], *srcs[i])
	}
	if len(saved.TicketTypes) > 0 {
		next.TicketTypes = map[string]*schema.DesignStepStat{}
		for typ, stat := range saved.TicketTypes {
			step := stat
			add(&step, measured.TicketTypes[typ])
			next.TicketTypes[typ] = step
		}
	}
	return next, added
}
