// Package verifycover checks that the verify plans of a Design leave no Mock
// states line of its spec unchecked.
package verifycover

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/elentok/gx/tickets/ticketspec/mocklist"
)

// RetainedPlanPath is where the verify plan of a Design's Slice epic is saved.
func RetainedPlanPath(designDir, epic string) string {
	return filepath.Join(designDir, "verify-plans", epic+".yaml")
}

// Check refuses plan when a Mock states line of spec is named by no story.
// position is the Slice's 1-based place in split, or 0 outside a draft split. A
// split's Slices are planned one run at a time, so it passes until every other
// Slice has a retained plan.
func Check(designDir string, position int, split ticketspec.ManifestSplit, plan ticketspec.VerifyPlan, spec string) error {
	// Without a draft split, nothing says which Slice owns a line.
	if position == 0 && (len(split.Slices) > 1 || len(tickets.LoadEpicTicketMD(designDir).Slices) > 1) {
		return nil
	}
	plans := []ticketspec.VerifyPlan{plan}
	for i, s := range split.Slices {
		if i == position-1 || s.Refactor {
			continue
		}
		data, err := os.ReadFile(RetainedPlanPath(designDir, s.Epic))
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		saved, err := ticketspec.ParseVerifyPlan(data)
		if err != nil {
			return fmt.Errorf("read retained verify plan of %s: %w", s.Epic, err)
		}
		plans = append(plans, saved)
	}
	var states []string
	for _, p := range plans {
		for _, s := range p.Stories {
			states = append(states, s.MockStates...)
		}
	}
	verification, _ := ticketspec.SpecSection(spec, "Verification")
	if lines := mocklist.Uncovered(verification, states); len(lines) > 0 {
		return fmt.Errorf("no story names the state of these Mock states lines; "+
			"list each state in the mock_states of the story it belongs to:\n%s", strings.Join(lines, "\n"))
	}
	return nil
}
