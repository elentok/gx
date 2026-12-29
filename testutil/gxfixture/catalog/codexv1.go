package catalog

import (
	"strings"

	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/codexv1seed"
	"github.com/elentok/gx/tickets"
)

func init() {
	Scenarios["codex-v1"] = codexV1Scenario()
}

// codexV1Scenario is the world of the v1 refusals. The strongest tier, which a
// charting Design runs on, is the v1 model; the worker tier is not, so another
// Design model can be picked. A map past charting launches on the worker tier,
// which keeps its Design off the v1 model.
func codexV1Scenario() scenario {
	var models []agentfake.ProbeModel
	for _, m := range agentfake.DefaultCodexModels() {
		// The picker mock's short list has no family newer than 5.5.
		if m.ID == "gpt-6-mini" || m.ID == "gpt-5.6-codex" {
			continue
		}
		m.Harness = "codex"
		models = append(models, m)
	}
	var epics []epic
	steps := map[string]string{}
	for _, m := range []struct {
		addr string
		step tickets.DesignStep
	}{
		{codexv1seed.ExitedMap, tickets.StepChart},
		{codexv1seed.LiveMap, tickets.StepResolveTickets},
		{codexv1seed.ReadyMap, tickets.StepChart},
	} {
		_, name, _ := strings.Cut(m.addr, ":")
		epics = append(epics, epic{Project: project, Name: name})
		steps[m.addr] = string(m.step)
	}
	return scenario{
		Codex:        true,
		ModelFakes:   true,
		Commands:     &agentfake.ProbeConfig{Models: models},
		Epics:        epics,
		DesignSteps:  steps,
		OpenDesigns:  []string{codexv1seed.ExitedMap, codexv1seed.LiveMap},
		ProjectExtra: map[string]string{project: `,"agents":{"default-harness":"codex","codex":{"model":"gpt-5.5-codex","effort":"medium","light":{"model":"gpt-5.5-codex"},"strongest":{"model":"` + codexv1seed.V1Model + `","effort":"high"}}}`},
		PostStart:    codexv1seed.Seed,
	}
}
