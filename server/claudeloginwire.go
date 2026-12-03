package server

import (
	"log/slog"
	"slices"

	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

func newClaudeLogin(cfg Config, events *broker.Broker, guards *runs.Guards, log *slog.Logger, ticketsWaiting func() bool) *claudelogin.Login {
	changed := func() { events.Publish(loginwire.EventClaudeLoginChanged, "") }
	login := claudelogin.New(claudelogin.Deps{
		Env: cfg.Env, LookPath: cfg.LookPath, StateDir: cfg.StateDir, Log: log, Options: cfg.ClaudeLogin,
		Changed: changed, TicketsWaiting: ticketsWaiting,
	})
	login.OnSignInChange(changed)
	// The claim pass lifts or sets the hold and publishes the verdicts.
	login.OnChange(func(_, _ claudelogin.Status) { guards.Kick() })
	return login
}

// claudeTicketsWaiting reports whether a queued ticket or a running agent
// waits for the Claude login.
func claudeTicketsWaiting(explain *sched.Explainer, registry *runs.Registry) bool {
	return slices.ContainsFunc(registry.List(), func(r runs.TrackedRun) bool { return r.LoginHold != nil }) ||
		slices.ContainsFunc(explain.Pending(), func(row wire.PendingRow) bool {
			return row.Verdict == wire.VerdictClaudeLoggedOut || row.Verdict == wire.VerdictClaudeKeychainLocked
		})
}

// ClaudeLogin is the server's view of the Claude login.
func (s *Server) ClaudeLogin() *claudelogin.Login { return s.claudeLogin }
