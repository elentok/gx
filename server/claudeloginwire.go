package server

import (
	"log/slog"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/runs"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

func newClaudeLogin(cfg Config, events *broker.Broker, guards *runs.Guards, log *slog.Logger) *claudelogin.Login {
	login := claudelogin.New(claudelogin.Deps{
		Env: cfg.Env, LookPath: cfg.LookPath, StateDir: cfg.StateDir, Log: log, Options: cfg.ClaudeLogin,
		Changed: func() { events.Publish(loginwire.EventClaudeLoginChanged, "") },
		// No route runs a sign-in yet, so nothing needs the real answer.
		TicketsWaiting: func() bool { return false },
	})
	// The claim pass lifts or sets the hold and publishes the verdicts.
	login.OnChange(func(_, _ claudelogin.Status) { guards.Kick() })
	return login
}

// ClaudeLogin is the server's view of the Claude login.
func (s *Server) ClaudeLogin() *claudelogin.Login { return s.claudeLogin }
