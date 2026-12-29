package recovery

import (
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agentskill"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// ImplementSkill is the worker skill of every type with no skill of its own.
const ImplementSkill = "gx-implement"

const (
	oneOffSkill      = "gx-one-off"
	evolveSkill      = "gx-evolve"
	investigateSkill = "gx-investigate"
)

// LaunchSkill is the skill an agent starts under. Prompt tickets (the
// one-offs) get one that keeps the TDD rules out of the way, and investigate
// and diagnose tickets run gx-investigate's unattended mode. Every other type
// is decided by agentskill.LaunchSkill.
func LaunchSkill(t tickets.Ticket) string {
	switch {
	case t.Type == string(schema.TypePrompt), t.Type == string(schema.TypeTrunkConflict):
		return oneOffSkill
	case t.Type == string(schema.TypeEvolve):
		return evolveSkill
	case t.Type == string(schema.TypeInvestigate), t.Type == string(schema.TypeDiagnose):
		return investigateSkill
	}
	return agentskill.LaunchSkill(t, ImplementSkill)
}

// LaunchPrompt is the first prompt of an agent: the skill command and the
// ticket address. A launch note never rides in it: a long one makes Claude
// Code take the typed keys as a paste (see the launcher's note file).
func LaunchPrompt(agentKind agent.AgentKind, skill, address string) string {
	return agentskill.SkillPrompt(agentKind, skill, address)
}
