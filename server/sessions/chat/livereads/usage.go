package livereads

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
)

// ConversationUsage returns request input and cumulative usage, refreshed at
// most every usageRefresh while a turn runs.
func (l *Reads) ConversationUsage(m chat.Meta) *wire.SessionUsage {
	path, _, ok := l.chat.Transcript(m.ID, m)
	if !ok {
		return nil
	}
	return l.limitUsage(path, m.Status, func() *wire.SessionUsage { return l.readUsage(m.Harness, path) })
}

// readUsage follows each transcript, including each Claude subagent's, which is
// followed on its own.
func (l *Reads) readUsage(agent, path string) *wire.SessionUsage {
	if agent == string(harness.Codex) {
		usage, err := l.codexUsage.Read(path)
		if err != nil || usage.Total.Total == 0 {
			return nil
		}
		current := codexBreakdown(usage.Latest)
		result := &wire.SessionUsage{
			TotalTokens: usage.Total.Total, Totals: codexBreakdown(usage.Total),
			FirstContext: usage.First, PeakContext: usage.Peak,
			Compactions: usage.Compactions, ContextStale: usage.Stale,
			ModelContextWindow: usage.Capacity, Scope: "thread",
		}
		if usage.EstimatedCost > 0 {
			result.EstimatedCost = &usage.EstimatedCost
		}
		if current.InputTokens != nil {
			result.InputTokens = int(*current.InputTokens)
			if current.CacheReadTokens != nil {
				result.CacheReadTokens = int(*current.CacheReadTokens)
			}
			if current.CacheCreationTokens != nil {
				result.CacheCreationTokens = int(*current.CacheCreationTokens)
			}
		}
		return result
	}
	if agent != string(harness.Claude) {
		return nil
	}
	current, err := l.chat.ReportedUsage(path)
	if err != nil {
		return nil
	}
	main, err := l.claudeUsage.Read(path)
	if err != nil {
		return nil
	}
	total := main
	files, err := filepath.Glob(filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "*.jsonl"))
	if err != nil {
		return nil
	}
	for _, file := range files {
		sub, err := l.claudeUsage.Read(file)
		if err != nil {
			return nil
		}
		total.Input += sub.Input
		total.Cached += sub.Cached
		total.Written += sub.Written
		total.Output += sub.Output
		total.Total += sub.Total
		total.Cost += sub.Cost
	}
	subTokens := total.Total - main.Total
	return &wire.SessionUsage{
		InputTokens: current.InputTokens, CacheReadTokens: current.CacheReadInputTokens,
		CacheCreationTokens: current.CacheCreationInputTokens,
		TotalTokens:         total.Total, EstimatedCost: &total.Cost,
		FirstContext: main.First, PeakContext: main.Peak,
		Compactions: main.Compactions, ContextStale: main.Stale, Scope: "conversation",
		MainTokens: &main.Total, SubagentTokens: &subTokens,
		Totals: &wire.SessionTokenTotals{
			InputTokens: &total.Input, CacheReadTokens: &total.Cached,
			CacheCreationTokens: &total.Written, OutputTokens: &total.Output,
		},
	}
}

func codexBreakdown(u codexsession.TokenBreakdown) *wire.SessionTokenTotals {
	result := &wire.SessionTokenTotals{
		CacheReadTokens: u.Cached, CacheCreationTokens: u.Written,
		OutputTokens: u.Output, ReasoningTokens: u.Reasoning,
	}
	// Preserve unknown categories in older rollouts instead of manufacturing zeros.
	if u.Input != nil && u.Cached != nil {
		input := *u.Input - *u.Cached
		if u.Written != nil {
			input -= *u.Written
		}
		input = max(0, input)
		result.InputTokens = &input
	}
	return result
}
