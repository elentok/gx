package livereads

import (
	"path/filepath"
	"strings"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/ralphloop/metrics"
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
		result := &wire.SessionUsage{
			FirstContext: usage.First, PeakContext: usage.Peak,
			Compactions: usage.Compactions, ContextStale: usage.Stale,
			ModelContextWindow: usage.Capacity, Scope: "thread",
		}
		if usage.EstimatedCost > 0 {
			result.EstimatedCost = &usage.EstimatedCost
			result.Cost = codexCostBreakdown(usage)
		}
		result.InputTokens, result.CacheReadTokens, result.CacheCreationTokens = codexRequestInput(usage.Latest)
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
	var subs []metrics.TranscriptFileUsage
	for _, file := range files {
		sub, err := l.claudeUsage.Read(file)
		if err != nil {
			return nil
		}
		subs = append(subs, sub)
		total.Input += sub.Input
		total.Cached += sub.Cached
		total.Written += sub.Written
		total.Output += sub.Output
		total.Total += sub.Total
		total.Cost += sub.Cost
	}
	return &wire.SessionUsage{
		InputTokens: current.InputTokens, CacheReadTokens: current.CacheReadInputTokens,
		CacheCreationTokens: current.CacheCreationInputTokens,
		EstimatedCost:       &total.Cost,
		FirstContext:        main.First, PeakContext: main.Peak,
		Compactions: main.Compactions, ContextStale: main.Stale, Scope: "conversation",
		Cost: claudeBreakdown(main, subs),
	}
}

// codexRequestInput splits a Codex request's input into fresh, cache read and
// cache write tokens. All are zero for older rollouts that report no split.
func codexRequestInput(u codexsession.TokenBreakdown) (input, cacheRead, cacheWrite int) {
	if u.Input == nil || u.Cached == nil {
		return 0, 0, 0
	}
	input, cacheRead = int(*u.Input-*u.Cached), int(*u.Cached)
	if u.Written != nil {
		cacheWrite = int(*u.Written)
		input -= cacheWrite
	}
	return max(0, input), cacheRead, cacheWrite
}
