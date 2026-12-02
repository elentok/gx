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

// DesignNumbers is what a measurement of a Design's transcripts and map found.
type DesignNumbers struct {
	// Timed is false when the transcripts do not bound the Design's steps, so
	// their time and cost cannot be trusted.
	Timed   bool
	Steps   schema.DesignStepStats
	Writers schema.DesignWriterStats
	Faults  schema.DesignFaults
}

// BackfillDesignStats fills the stats of the past Designs under root: the maps
// past Branch that have no gx version. A saved value is never replaced, as the
// transcripts it came from may be gone by now. totals is as in
// BackfillTicketTotals.
func BackfillDesignStats(
	root string,
	measure func(mapName, mapDir string) (DesignNumbers, error),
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
		if impl, ok := loops[m.Name+tickets.ImplEpicSuffix]; ok && m.DesignBuildCost == nil {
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
func fillDesignStats(m tickets.Epic, numbers DesignNumbers) (bool, error) {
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
