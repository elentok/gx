package marketing

import (
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

func TestAddInitiative_BeforeAddDesignsKeepsItsDesignStep(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 3, 4, 12, 30, 0, 0, time.UTC)
	sc := spec.Scenario{
		EpicMeta:    map[string]string{},
		EpicBody:    map[string]string{},
		DesignSteps: map[string]string{},
	}

	addInitiative(&sc, now)
	addDesigns(&sc, now)

	if got, want := sc.DesignSteps[invitesAddr], string(tickets.StepChart); got != want {
		t.Errorf("design step of %s = %q, want %q", invitesAddr, got, want)
	}
}
