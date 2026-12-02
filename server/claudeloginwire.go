package server

import (
	"log/slog"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/claudelogin"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

func newClaudeLogin(cfg Config, events *broker.Broker, log *slog.Logger) *claudelogin.Login {
	return claudelogin.New(claudelogin.Deps{
		Env: cfg.Env, LookPath: cfg.LookPath, StateDir: cfg.StateDir, Log: log, Options: cfg.ClaudeLogin,
		Changed: func() { events.Publish(loginwire.EventClaudeLoginChanged, "") },
	})
}

// ClaudeLogin is the server's view of the Claude login.
func (s *Server) ClaudeLogin() *claudelogin.Login { return s.claudeLogin }
