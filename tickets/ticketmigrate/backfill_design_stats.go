package ticketmigrate

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

// BackfillDesignStats fills the stats of the past Designs under root: the maps
// past Branch that have no gx version. A saved value is never replaced, as the
// transcripts it came from may be gone by now. totals is as in
// BackfillTicketTotals.
func BackfillDesignStats(
	root string,
	measure func(mapName, mapDir string) (schema.DesignStats, error),
	totals func(ids []string) (int64, float64, error),
) ([]tickets.MigrationChange, error) {
	// A map's -impl epic can be in another of the live, archived and aged-out
	// lists, so all are collected before any map is filled.
	var past []tickets.Epic
	loops := map[string]tickets.Epic{}
	if _, err := forEachEpic(root, func(e *tickets.Epic) ([]tickets.MigrationChange, error) {
		step := tickets.DesignStep(e.DesignStep)
		if !e.IsMap {
			if _, ok := loops[e.Name]; !ok {
				loops[e.Name] = *e
			}
		} else if (step == tickets.StepBranch || step == tickets.StepDone) && e.DesignGxVersion == "" {
			past = append(past, *e)
		}
		return nil, nil
	}); err != nil {
		return nil, err
	}

	var changes []tickets.MigrationChange
	for _, m := range past {
		numbers, err := measure(m.Name, m.Path)
		if err != nil {
			return changes, fmt.Errorf("measuring %s: %w", m.Path, err)
		}
		changed, err := fillDesignStats(m, numbers)
		if err != nil {
			return changes, err
		}
		if impl, ok := loops[frozenImplName(m.Name)]; ok && m.DesignBuildCost == nil {
			cost, ok, err := buildCost(impl, totals)
			if err != nil {
				return changes, err
			}
			if ok {
				if err := epicstamp.StampEpicFieldsInner(m.Path, map[string]any{"design_build_cost": cost}); err != nil {
					return changes, err
				}
				changed = true
			}
		}
		if changed {
			changes = append(changes, tickets.MigrationChange{
				Path:  filepath.Join(m.Path, "ticket.md"),
				Notes: []string{"Design stats backfilled"},
			})
		}
	}
	return changes, nil
}

// buildCost is the mean cost of impl's done implementation tickets that have a
// readable session; ok is false when none has one, or while impl is still being
// built: the cost is stamped once, so a part of it would stay.
func buildCost(impl tickets.Epic, totals func(ids []string) (int64, float64, error)) (cost float64, ok bool, err error) {
	parents := impl.ForkParents()
	var costed int
	for _, t := range impl.Tickets {
		if schema.TicketType(t.Type) != schema.TypeImplement {
			continue
		}
		if !t.IsTerminal() {
			return 0, false, nil
		}
		if parents.IsReviewFix(t) || !t.IsDone() {
			continue
		}
		st, err := schema.ParseTicket(t.FilePath())
		if err != nil {
			return 0, false, err
		}
		if len(st.SessionIDs) == 0 {
			continue
		}
		_, one, err := totals(st.SessionIDs)
		if errors.Is(err, ErrUnreadable) {
			continue
		}
		if err != nil {
			return 0, false, fmt.Errorf("totals of %s: %w", t.FilePath(), err)
		}
		cost += one
		costed++
	}
	if costed == 0 {
		return 0, false, nil
	}
	return cost / float64(costed), true, nil
}

// fillDesignStats adds to the map m what numbers measured and m lacks.
func fillDesignStats(m tickets.Epic, numbers schema.DesignStats) (bool, error) {
	// A past Design has no claim check and no progress file to count these from.
	numbers.Steps.ClaimCheck = nil
	numbers.Faults.WrongClaims, numbers.Faults.RefusedHandIns, numbers.Faults.RestartedWriters = nil, nil, nil
	if !numbers.Timed {
		numbers.Steps, numbers.Writers = schema.DesignStepStats{}, nil
	}

	var savedSteps schema.DesignStepStats
	if m.DesignStepStats != nil {
		savedSteps = *m.DesignStepStats
	}
	var savedFaults schema.DesignFaults
	if m.DesignFaults != nil {
		savedFaults = *m.DesignFaults
	}

	// A field with nothing new stays as it is, or off the map.
	fields := map[string]any{}
	if steps := savedSteps.Over(numbers.Steps); !reflect.DeepEqual(steps, savedSteps) {
		fields["design_step_stats"] = steps
	}
	if writers := m.DesignWriterStats.Over(numbers.Writers); !reflect.DeepEqual(writers, m.DesignWriterStats) {
		fields["design_writer_stats"] = writers
	}
	if faults := savedFaults.Over(numbers.Faults); !reflect.DeepEqual(faults, savedFaults) {
		fields["design_faults"] = faults
	}
	if len(fields) == 0 {
		return false, nil
	}
	return true, epicstamp.OverwriteEpicFieldsInner(m.Path, fields)
}

// BackfillDesignGrilling adds the steps measured later (chart, tickets,
// spec grilling and findings grilling) to the past Designs under root that
// saved their stats before. The measure also cuts the grilling out of the spec
// and the review, so those two are replaced when it measured them; otherwise
// the grilling would count twice. A Design whose transcripts are gone, or that
// already has any of the new steps, stays as it is.
func BackfillDesignGrilling(
	root string,
	measure func(mapName, mapDir string) (schema.DesignStats, error),
) ([]tickets.MigrationChange, error) {
	var changes []tickets.MigrationChange
	_, err := forEachEpic(root, func(e *tickets.Epic) ([]tickets.MigrationChange, error) {
		step := tickets.DesignStep(e.DesignStep)
		if !e.IsMap || e.DesignStepStats == nil || (step != tickets.StepBranch && step != tickets.StepDone) {
			return nil, nil
		}
		saved := *e.DesignStepStats
		if saved.Chart != nil || saved.Tickets != nil || saved.SpecGrilling != nil || saved.FindingsGrilling != nil {
			return nil, nil
		}
		numbers, err := measure(e.Name, e.Path)
		if err != nil {
			return nil, fmt.Errorf("measuring %s: %w", e.Path, err)
		}
		if !numbers.Timed {
			return nil, nil
		}
		next := saved
		next.Chart, next.Tickets, next.TicketTypes = numbers.Steps.Chart, numbers.Steps.Tickets, numbers.Steps.TicketTypes
		next.SpecGrilling, next.FindingsGrilling = numbers.Steps.SpecGrilling, numbers.Steps.FindingsGrilling
		if numbers.Steps.Spec != nil {
			next.Spec = numbers.Steps.Spec
		}
		if numbers.Steps.Review != nil {
			next.Review = numbers.Steps.Review
		}
		if reflect.DeepEqual(next, saved) {
			return nil, nil
		}
		if err := epicstamp.OverwriteEpicFieldsInner(e.Path, map[string]any{"design_step_stats": next}); err != nil {
			return nil, err
		}
		changes = append(changes, tickets.MigrationChange{
			Path:  filepath.Join(e.Path, "ticket.md"),
			Notes: []string{"Design chart, tickets and grilling steps backfilled"},
		})
		return nil, nil
	})
	return changes, err
}
