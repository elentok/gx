package ticketmigrate

import (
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
// transcripts it came from may be gone by now.
func BackfillDesignStats(
	root string,
	measure func(mapName, mapDir string) (DesignNumbers, error),
) ([]tickets.MigrationChange, error) {
	return forEachEpic(root, func(m *tickets.Epic) ([]tickets.MigrationChange, error) {
		step := tickets.DesignStep(m.DesignStep)
		past := (step == tickets.StepBranch || step == tickets.StepDone) && m.DesignGxVersion == ""
		if !m.IsMap || !past {
			return nil, nil
		}
		numbers, err := measure(m.Name, m.Path)
		if err != nil {
			return nil, fmt.Errorf("measuring %s: %w", m.Path, err)
		}
		changed, err := fillDesignStats(*m, numbers)
		if err != nil || !changed {
			return nil, err
		}
		return []tickets.MigrationChange{{
			Path:  filepath.Join(m.Path, "ticket.md"),
			Notes: []string{"Design stats backfilled"},
		}}, nil
	})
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
