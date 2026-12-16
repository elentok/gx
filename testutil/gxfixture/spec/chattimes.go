package spec

import (
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/tickets"
)

// ChatTimesScenario is one Claude Chat session and one Claude Design session
// whose transcripts span several days (see bgtx.AgentsChatTimes and
// bgtx.DesignChatTimes). The verify tickets of the chat times start it.
func ChatTimesScenario() scenario {
	const mapAddr = project + ":design-epic"
	return scenario{
		Epics:       []epic{{project, "design-epic", nil}},
		DesignSteps: map[string]string{mapAddr: string(tickets.StepResolveTickets)},
		Chat:        true,
		Sessions: []sessionSpec{
			{Project: project, Prompt: "hello", BgSeed: bgtx.ChatTimesSeed(false)},
			{Project: project, Prompt: "hello", Link: mapAddr, BgSeed: bgtx.ChatTimesSeed(true)},
		},
	}
}
