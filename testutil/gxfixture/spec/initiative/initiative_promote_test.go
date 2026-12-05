package initiativespec

import (
	"testing"

	"github.com/elentok/gx/tickets/initiative"
)

func TestPromoteMilestoneScenario_LinksItsOneMilestoneToTheMap(t *testing.T) {
	t.Parallel()
	live, _ := loadInitiativeScenario(t, PromoteMilestoneScenario())
	ms := initiative.ParseBody(findLive(t, live, InitiativeSlug).Body).Milestones
	if len(ms) != 1 || ms[0].Value.Design != InitiativeDesign1 {
		t.Errorf("milestones = %+v, want one linked to %s", ms, InitiativeDesign1)
	}
}

func TestInitiativeImagesScenario_HasOneUnlinkedMilestone(t *testing.T) {
	t.Parallel()
	live, _ := loadInitiativeScenario(t, InitiativeImagesScenario())
	ms := initiative.ParseBody(findLive(t, live, InitiativeSlug).Body).Milestones
	if len(ms) != 1 || ms[0].Value.Design != "" || ms[0].Raw != "" {
		t.Errorf("milestones = %+v, want one parsed line with no Design", ms)
	}
}
