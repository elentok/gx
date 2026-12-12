package server

import "github.com/elentok/gx/server/stats"

// claudeStatsStore reads the Claude usage the collector writes to spend.db.
func claudeStatsStore(cfg Config) stats.ClaudeUsage {
	return stats.SpendClaude{StateDir: cfg.StateDir}
}
