package catalog

import (
	"github.com/elentok/gx/testutil/gxfixture/spec"
	initiativespec "github.com/elentok/gx/testutil/gxfixture/spec/initiative"
)

func init() {
	Scenarios["promote-milestone"] = initiativespec.PromoteMilestoneScenario()
	Scenarios["promote-claude"] = spec.PromoteClaudeScenario()
	Scenarios["promote-codex"] = spec.PromoteCodexScenario()
	Scenarios["promote-web"] = spec.PromoteWebScenario()
	Scenarios["promote-hooks"] = spec.PromoteHooksScenario()
	Scenarios["promote-no-agent"] = spec.PromoteNoAgentScenario()
	Scenarios["initiative-images"] = initiativespec.InitiativeImagesScenario()
}
