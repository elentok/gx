package server

import (
	"log/slog"
	"slices"

	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/rest"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/sched"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/wire"
	loginwire "github.com/elentok/gx/server/wire/claudelogin"
)

// loginNotifier reads the server lazily: the web listener is built after the
// login.
type loginNotifier struct{ s *Server }

func (n loginNotifier) Notice(notice notify.ServerNotice) { n.s.chat.Notice(notice) }
func (n loginNotifier) WebURL() string                    { return n.s.WebURL() }

func newClaudeLogin(cfg Config, events *broker.Broker, guards *runs.Guards, log *slog.Logger, ticketsWaiting func() bool, notifier claudelogin.Notifier, rests *rest.Runner) *claudelogin.Login {
	changed := func() { events.Publish(loginwire.EventClaudeLoginChanged, "") }
	login := claudelogin.New(claudelogin.Deps{
		Env: cfg.Env, LookPath: cfg.LookPath, StateDir: cfg.StateDir, Log: log, Options: cfg.ClaudeLogin,
		Changed: changed, TicketsWaiting: ticketsWaiting, Notifier: notifier,
		Quiet: rests.Quiet, OnQuietEnd: rests.OnQuietEnd,
	})
	login.OnSignInChange(changed)
	// The claim pass lifts or sets the hold and publishes the verdicts.
	login.OnChange(func(_, _ claudelogin.Status) { guards.Kick() })
	return login
}

// sendAdvancesOnRecovery sends the steps that waited for the Claude login once
// it stops blocking.
func sendAdvancesOnRecovery(login *claudelogin.Login, p *sessprompt.Prompt) {
	login.OnChange(func(prev, next claudelogin.Status) {
		if prev.State.Blocking() && !next.State.Blocking() {
			sessprompt.SendWaitingAdvances(p)
		}
	})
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
