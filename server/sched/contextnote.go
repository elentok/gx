package sched

import (
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise"
)

// contextNoteSettings runs `gx agent context-note` after every tool call: the
// runner's Prompt waits for an idle agent, so it cannot reach a running turn.
const contextNoteSettings = `{"hooks":{"PostToolUse":[{"hooks":[{"type":"command","command":"gx agent context-note"}]}]}}`

// withContextNote adds the hook to an implement ticket's launch args.
func withContextNote(args []string, kind agent.AgentKind, ticketType string) []string {
	if !supervise.IsImplementType(ticketType) {
		return args
	}
	switch kind {
	case agent.AgentClaude:
		return harness.MergeClaudeSettings(append(args, "--settings", contextNoteSettings))
	case agent.AgentCodex:
		return append(args, harness.CodexContextNoteArgs()...)
	}
	return args
}
