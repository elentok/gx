package server

import (
	"log/slog"

	"github.com/elentok/gx/server/claudelogin"
)

func newClaudeLogin(cfg Config, log *slog.Logger) *claudelogin.Login {
	return claudelogin.New(claudelogin.Deps{
		Env: cfg.Env, LookPath: cfg.LookPath, StateDir: cfg.StateDir, Log: log, Options: cfg.ClaudeLogin,
	})
}

// ClaudeLogin is the server's view of the Claude login.
func (s *Server) ClaudeLogin() *claudelogin.Login { return s.claudeLogin }
