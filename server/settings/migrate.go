package settings

import (
	"log/slog"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/agentenv"
)

// MigrateConfigFile writes the config file migrations at server start and logs
// each server.tab-env entry the move skipped. An empty path or an unreadable
// file does nothing.
func MigrateConfigFile(log *slog.Logger, path string) {
	if path == "" {
		return
	}
	_, skipped, err := config.ReadMigratedForServer(path)
	if err == nil {
		logSkippedTabEnv(log, skipped)
	}
}

func logSkippedTabEnv(log *slog.Logger, skipped []agentenv.Skipped) {
	if log == nil {
		return
	}
	for _, s := range skipped {
		log.Warn("server.tab-env entry not moved to agents.env", "entry", s.Entry, "reason", s.Reason)
	}
}
