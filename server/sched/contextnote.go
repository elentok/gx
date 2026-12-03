package sched

import (
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise"
)

// contextNoteSettings runs `gx agent context-note` after every tool call: the
// runner's Prompt waits for an idle agent, so it cannot reach a running turn.
const contextNoteSettings = `{"hooks":{"PostToolUse":[{"hooks":[{"type":"command","command":"gx agent context-note"}]}]}}`

// withContextNote adds the hook to a Claude implement ticket's launch args.
func withContextNote(args []string, kind agent.AgentKind, ticketType string) []string {
	if kind != agent.AgentClaude || !supervise.IsImplementType(ticketType) {
		return args
	}
	return harness.MergeClaudeSettings(append(args, "--settings", contextNoteSettings))
}
