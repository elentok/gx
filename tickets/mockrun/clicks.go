package mockrun

import (
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/mockcapture"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"
)

// ClicksOptions name one state of a mock and its new build click list.
type ClicksOptions struct {
	TicketPath, ProjectDir string
	Mock, State            string
	// Clicks is the list as a state list gives it.
	Clicks string
	// Scenario replaces the state's fixture scenario; "" keeps the stored one.
	Scenario string
}

// SetClicks replaces the build click list that the check runs for one listed
// state. The new list changes the state's hash, so its results go stale.
func SetClicks(o ClicksOptions) error {
	clicks, err := mockcapture.ParseClicks(o.Clicks)
	if err != nil {
		return fmt.Errorf("--clicks: %w", err)
	}
	units, _, err := mockresults.CheckUnits(o.TicketPath, o.ProjectDir)
	if err != nil {
		return err
	}
	file := mockresults.Resolve(o.ProjectDir, o.Mock)
	if _, err := mockresults.ListedState(units, file, o.State); err != nil {
		return err
	}
	src, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	states, err := mockcapture.Parse(src)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	i := slices.IndexFunc(states, func(s mockcapture.State) bool { return s.Name == o.State })
	if i < 0 || states[i].Scenario == "" {
		return fmt.Errorf("mock %s stores no state list for state %q (an old or hand-written mock): save it with `gx mock save`", file, o.State)
	}
	by, err := address(o.TicketPath)
	if err != nil {
		return err
	}
	out, err := mockcapture.SetBuildClicks(src, o.State, clicks, by, time.Now())
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	if o.Scenario != "" {
		if out, err = mockcapture.SetScenario(out, o.State, o.Scenario); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return fsutil.WriteFileAtomic(file, out)
}

// address is the address of the ticket at path.
func address(path string) (string, error) {
	t, err := schema.ParseTicket(path)
	if err != nil {
		return "", err
	}
	a, ok := tickets.AddressOfPath(path, string(t.ID))
	if !ok {
		return "", fmt.Errorf("%s is not a ticket of the tracker", path)
	}
	return a.String(), nil
}
