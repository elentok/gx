package catalog

import (
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
)

// ScriptedDesignText is the scenario-owned text of design-scripted-text's first
// turn: one question card.
const ScriptedDesignText = "One question from the scenario.\n\n" +
	"❓ **Q1** - **Which door?**: Pick one.\n\n" +
	"```gx-question\ntype: options\nrecommended: a\noptions:\n" +
	"  - id: a\n    label: Front\n    consequence: Opens to the street.\n" +
	"  - id: b\n    label: Back\n    consequence: Opens to the yard.\n```"

func init() {
	const addr = project + ":design-epic"
	sc := spec.DesignScript(tickets.StepResolveTickets, agentfake.DesignTurnScripted, agentfake.DesignTurnRunEnd)
	sc.DesignByMap = map[string][]string{addr: sc.Design}
	sc.DesignTextByMap = map[string]string{addr: ScriptedDesignText}
	Scenarios["design-scripted-text"] = sc
}
