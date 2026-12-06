package sched

import (
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/supervise"
)

// withContextNote adds the hook to an implement ticket's launch args.
func withContextNote(args []string, kind agent.AgentKind, ticketType string) []string {
	if !supervise.IsImplementType(ticketType) {
		return args
	}
	switch kind {
	case agent.AgentClaude:
		return harness.MergeClaudeSettings(append(args, harness.ClaudeContextNoteArgs()...))
	case agent.AgentCodex:
		return append(args, harness.CodexContextNoteArgs()...)
	}
	return args
}
