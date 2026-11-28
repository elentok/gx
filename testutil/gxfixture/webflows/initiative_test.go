package webflows

import (
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	initiativespec "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
)

func TestInitiativeScenario_SeedsAndListsTheInitiative(t *testing.T) {
	t.Parallel()
	for scenario, want := range map[string][]string{
		"initiative-fresh":           {initiativespec.InitiativeSlug},
		"initiative-m1-implementing": {initiativespec.InitiativeSlug},
		"initiative-m1-gated":        {initiativespec.InitiativeSlug},
		"initiative-broken-links":    {initiativespec.InitiativeBrokenSlug},
		"initiative-stopped":         {initiativespec.InitiativeSlug},
		"initiative-finished":        {initiativespec.InitiativeSlug},
		"initiative-list":            {initiativespec.InitiativeSlug, initiativespec.InitiativeStoppedSlug},
		"initiative-epics-cards":     {initiativespec.InitiativeSlug},
		"initiative-gate-ready":      {initiativespec.InitiativeSlug},
		"initiative-resume":          {initiativespec.InitiativeSlug},
	} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			r := start(t, scenario)
			defer r.Stop(t)
			cmd := exec.Command(fixturetest.GxBin, "tickets", "epics", "--initiatives")
			cmd.Env, cmd.Dir = r.Env, r.Repo()
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("gx tickets epics --initiatives: %v\n%s", err, out)
			}
			got := strings.Fields(string(out))
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Errorf("Initiatives = %v, want %v", got, want)
			}
		})
	}
}
