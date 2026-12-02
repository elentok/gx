package catalog

import "github.com/elentok/gx/testutil/agentfake"

// ticket-writers-resume is the writing shape, whose session a test ends with
// `gx agents stop`. The session that replaces it follows the resume plan.
func init() {
	sc, _ := TicketWritersScenario("writing")
	sc.DesignByMap = map[string][]string{ticketWritersAt: {agentfake.DesignTurnResumeTickets}}
	Scenarios["ticket-writers-resume"] = sc
}
