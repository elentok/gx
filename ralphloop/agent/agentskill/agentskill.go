// Package agentskill picks the skill an iteration starts under and builds its
// prompt. It is split from ralphloop/agent so that package stays free of
// harness, tickets and tickets/schema.
package agentskill

import (
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// codeReviewSkill is the skill launched directly for type: code-review
// tickets instead of the worker skill (see LaunchSkill). It's launched as its
// own fresh /command rather than entered from inside a gx-implement session
// because gx-code-review sets disable-model-invocation: true, which blocks an
// in-session Skill-tool hand-off but not the harness starting a session with
// the command already resolved.
const codeReviewSkill = "gx-code-review"

const mockReviewSkill = "gx-mock-review"

// LaunchSkill is the skill an iteration on t starts under: workerSkill,
// unless t's type routes it to its own skill.
func LaunchSkill(t tickets.Ticket, workerSkill string) string {
	switch {
	case t.IsCodeReview():
		return codeReviewSkill
	case t.Type == string(schema.TypeMockReview):
		return mockReviewSkill
	case t.IsVerify():
		return agent.VerifySkill
	case t.Type == string(schema.TypePRText):
		return agent.PRTextSkill
	case t.Type == string(schema.TypeCIFix):
		return agent.CIFixSkill
	case t.Type == string(schema.TypeMerge):
		return agent.MergeSkill
	}
	return workerSkill
}

// SkillPrompt is the prompt that starts kind on skill for ticketAddr.
func SkillPrompt(kind agent.AgentKind, skill, ticketAddr string) string {
	return harness.SkillCommand(string(kind), skill, ticketAddr)
}
