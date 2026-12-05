package initiativespec

import (
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
)

// PromoteMilestoneScenario is a Milestone's uncharted Design with a live design
// session.
func PromoteMilestoneScenario() scenario {
	s := initiativeSectionsBase()
	s.milestones = initiativeMilestones()[:1]
	sc := initiativeScenario(InitiativeSlug, s)
	addDesign(&sc, InitiativeDesign1, "core", string(tickets.StepChart), "")
	addr := project + ":" + InitiativeDesign1
	sc.DesignByMap = map[string][]string{addr: {agentfake.DesignTurnPlain}}
	sc.OpenDesigns = []string{addr}
	return sc
}

// InitiativeImagesScenario is an Initiative with two images and one Milestone
// without a Design.
func InitiativeImagesScenario() scenario {
	const images = 2
	sc := initiativeScenario(InitiativeSlug, initiativeSections{
		prompt: "Make sync reliable on flaky networks.\n\n" + spec.SeededImagesList(InitiativeSlug, images),
		milestones: []initiative.Milestone{
			{Slug: "retry", Name: "Retry", Goal: "A dropped connection resumes where it stopped"},
		},
	})
	sc.EpicImages = map[string]int{project + ":" + InitiativeSlug: images}
	return sc
}
