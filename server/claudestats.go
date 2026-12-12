package server

import (
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/stats"
	"github.com/elentok/gx/tokenledger"
)

// claudeStatsStore reads the corrected Claude usage the collector writes, under
// the same store key (the home directory) it uses. Without a home there is no
// store to read.
func claudeStatsStore(cfg Config) stats.ClaudeUsage {
	home, err := config.DirsFrom(cfg.Env).Home()
	if err != nil {
		return nil
	}
	return stats.ClaudeStore{Ledger: tokenledger.OpenClaude(cfg.StateDir), Store: home}
}
