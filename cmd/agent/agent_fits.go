package agent

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/ralphloop/agent"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/tickets"
)

// stepGrowth is the padded median context growth of each design step. The
// grill-findings through branch steps run as one block, so they share a value.
var stepGrowth = map[string]int{
	// Entering the spec step needs the redraft room plus the first draft and one round.
	string(tickets.StepSpec):           40_000,
	fitsSpecRedraft:                    25_000,
	fitsClaimCheck:                     25_000,
	string(tickets.StepReview):         20_000,
	string(tickets.StepResolveTickets): 50_000,
	string(tickets.StepChart):          60_000,
	string(tickets.StepGrillFindings):  80_000,
	string(tickets.StepCreateTickets):  80_000,
	string(tickets.StepBranch):         80_000,
	string(tickets.StepDone):           0,
}

// These are --fits names only, not Design steps: each asks whether one more
// round of that work fits.
const (
	fitsSpecRedraft = "spec-redraft"
	fitsClaimCheck  = "claim-check"
)

// checkFitsStep refuses a step that is not a Design step.
func checkFitsStep(step string) error {
	if _, ok := stepGrowth[step]; ok {
		return nil
	}
	spec, _ := tickets.FlowSpecFor(tickets.FlowDesign)
	valid := make([]string, 0, len(stepGrowth))
	for _, s := range spec.Steps {
		if _, ok := stepGrowth[s]; ok && !slices.Contains(valid, s) {
			valid = append(valid, s)
		}
	}
	valid = append(valid, fitsSpecRedraft, fitsClaimCheck)
	return fmt.Errorf("step %q; want one of %s", step, strings.Join(valid, ", "))
}

// runAgentFits prints the used tokens, the step's growth and the ceiling, and
// returns an ExitError{1} when the step would not stay under the ceiling.
// Any other error means the caller should treat the answer as "stop".
func runAgentFits(d Deps, out io.Writer, agentKind, session, cwd, stepName string) error {
	if err := checkFitsStep(stepName); err != nil {
		return err
	}
	if id := d.Getenv(holder.AgentSessionEnv); id != "" {
		on, err := d.ReadAutoAdvance(id)
		if err != nil {
			return err
		}
		if !on {
			fmt.Fprintln(out, "auto-advance is off")
			fmt.Fprintln(out, "stop")
			return &cmdbase.ExitError{Code: 1}
		}
	}
	_, used, err := runAgentContextWindow(d, agentKind, session, cwd)
	if errors.Is(err, errCodexNoUsage) {
		// A fresh Codex session has made no model call yet: it has used nothing.
		used, err = 0, nil
	}
	if err != nil {
		return err
	}
	growth := stepGrowth[stepName]
	ceiling := agent.SmartZoneCeiling
	fmt.Fprintf(out, "used=%d growth=%d ceiling=%d\n", used, growth, ceiling)
	// A session that has used nothing always fits: stopping cannot save any context.
	if stepName != string(tickets.StepDone) && used > 0 && used+growth >= ceiling {
		fmt.Fprintln(out, "stop")
		return &cmdbase.ExitError{Code: 1}
	}
	fmt.Fprintln(out, "fits")
	return nil
}

// readServerAutoAdvance reads the switch live from the server. A session the
// server does not list is an error, so the caller stops instead of chaining.
func readServerAutoAdvance(dirs config.Dirs, sessionID string) (bool, error) {
	s, err := agentsession.ServerSession(dirs, sessionID)
	if err != nil {
		return false, err
	}
	return s.AutoAdvance, nil
}
