package epicwrite

import (
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/initiative"
	"github.com/elentok/gx/tickets/schema"
)

// CreateInitiative creates an open Initiative epic from a prompt and the
// optional Agent's findings. It checks no name rules beyond CreateEpic's: each
// caller has its own.
func CreateInitiative(conversationsDir, projectDir, name, prompt, findings string) (string, error) {
	fields := EpicFields{Kind: tickets.KindInitiative, Status: string(schema.StatusOpen)}
	return CreateEpic(conversationsDir, projectDir, name, fields, initiative.PromptBody(prompt, findings))
}
