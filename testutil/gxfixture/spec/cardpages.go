package spec

import (
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/bgtx"
	"github.com/elentok/gx/tickets"
)

// CardPagesScenario is the card-pages scenario: two Working Claude sessions,
// each with a running and a finished subagent, on the Design page of
// design-epic and on neither.
func CardPagesScenario() Scenario {
	const mapAddr = project + ":design-epic"
	session := func(key, link, round string) SessionSpec {
		return bgClaudeSession(link, key, agentfake.ChatSlowMarker+" "+key, 2, bgSeed(bgtx.CardPage(round), nil))
	}
	return Scenario{
		Epics:       []Epic{{Project: project, Name: "design-epic"}},
		DesignSteps: map[string]string{mapAddr: string(tickets.StepResolveTickets)},
		Chat:        true,
		Sessions:    []SessionSpec{session("card-design", mapAddr, ""), session("card-plain", "", "")},
	}
}
