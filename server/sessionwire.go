package server

import (
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/alerting"
	"github.com/elentok/gx/server/sessions/blockreport"
	"github.com/elentok/gx/server/settings"
	"github.com/elentok/gx/server/webpush"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// sessionPush is the push sink of callers that have not merged yet (tickets,
// recovery): the config's, else the dispatcher, which holds each event for its
// merge delay.
func sessionPush(s *Server) alerting.PushSender {
	if s.cfg.SessionPush != nil {
		return s.cfg.SessionPush
	}
	return dispatcherPush{s.push, false}
}

// bannerPush is the sink of the session Banner, which has already merged for
// a second, so the dispatcher sends at once.
func bannerPush(s *Server) alerting.PushSender {
	if s.cfg.SessionPush != nil {
		return s.cfg.SessionPush
	}
	return dispatcherPush{s.push, true}
}

type dispatcherPush struct {
	d   *webpush.Dispatcher
	now bool
}

func (p dispatcherPush) SendPush(title, body, path, tag string, urgent bool) {
	ev := webpush.Event{Title: title, Body: body, Path: path, Tag: tag, Urgent: urgent}
	if p.now {
		p.d.PushNow(ev)
		return
	}
	p.d.Push(ev)
}

// newManager copies the fields it needs from s at call time, so s must have
// them set (projects, harness, sessionChat and liveReads come late in New).
func newManager(s *Server) *sessions.Manager {
	return sessions.NewManager(sessions.ManagerDeps{
		Cfg: sessions.SessionsConfig{
			SessionsDir: s.cfg.SessionsDir, ConversationsDir: s.cfg.ConversationsDir,
			TicketStore: s.cfg.TicketStore, Env: s.cfg.Env, Holder: s.cfg.Holder,
			Notifier: s.cfg.Notifier, Player: s.cfg.Player,
			SessionBannerDelay: s.cfg.SessionBannerDelay, SessionExitCleanupDelay: s.cfg.SessionExitCleanupDelay,
		},
		Log:      s.log,
		Events:   s.events,
		Projects: s.projects,
		Settings: &s.settings,
		Harness:  s.harness,
		Idx:      s.idx,
		Chat:     s.sessionChat,
		Reads:    s.liveReads,
		Focus:    s.focus,
		AFK:      s.afk,
		Alerts:   s.chat,
		Queue:    s.queue,
		DiffDirs: s.diffDirs,
		Host:     sessionHost{s},
		Prompter: s.prompt,
		Designs:  s.designs,
		Rollouts: sessionHost{s},
		Models:   s.cfg.Models,
		Env:      s.cfg.Env,

		Workspaces:  s.workspaces,
		ClaudeLogin: claudelogin.SessionLogin{Login: s.claudeLogin},
		Blocked:     blockreport.Deps{Delay: s.cfg.BlockReportDelay, File: s.recovery.FileUnreadableBlock},
	})
}

// newResumer needs s.sessions and s.designs set.
func newResumer(s *Server) *sessions.Resumer {
	return sessions.NewResumer(s.sessions, s.designs.Promoter.GuardRelaunch)
}

// fixAgentHost is the Server as the fix agent sees it.
// FindTicket and MigrationFailures come from sessionHost and the Server.
type fixAgentHost struct{ sessionHost }

func (h fixAgentHost) CreateSession(req wire.CreateSessionRequest, remoteControl string) (wire.SessionResult, error) {
	return h.sessions.CreateSession(req, sessions.SessionCtx{RemoteControl: remoteControl})
}

func (h fixAgentHost) LaunchHarness(project string) string { return h.projects.LaunchHarness(project) }
func (h fixAgentHost) TicketStore() string                 { return h.cfg.TicketStore }
func (h fixAgentHost) Settings() *settings.Settings        { return h.settings.Load() }

// sessionHost is the Server as the sessions package, and the other packages
// that call into the Manager through their Host interfaces, see it. Its
// methods forward to the Manager or the owner of the call.
type sessionHost struct{ *Server }

// ListSessions reads every session dir, oldest first.
func (h sessionHost) ListSessions() ([]wire.SessionInfo, error) { return h.sessions.ListSessions() }

// SessionDir finds a session's dir and meta by id.
func (h sessionHost) SessionDir(id string) (string, sessions.Meta, wire.SessionResult, error) {
	return h.sessions.SessionDir(id)
}

// FindTicket is sessions.Host's lookup, served by the ticket writer.
func (h sessionHost) FindTicket(address string) (queue.TicketRef, bool, error) {
	return h.writer.FindTicket(address)
}

// CodexRolloutExists is the sessions rollouts lookup, served by the launcher.
func (h sessionHost) OwnEpicTicket(addr tickets.Address) (tickets.Ticket, bool) {
	return h.writer.OwnEpicTicket(addr)
}

func (h sessionHost) CodexRolloutExists(cwd, id string) bool {
	return h.launcher.CodexRolloutExists(cwd, id)
}
