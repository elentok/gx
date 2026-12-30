package server

import (
	"log/slog"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/budget"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/queue"
	srvrecovery "github.com/elentok/gx/server/recovery"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/sessioncost"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/chat"
	sessprompt "github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/sessions/startinitiative"
	"github.com/elentok/gx/server/web"
	"github.com/elentok/gx/server/webauth"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/workspaces"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/promotecopy"
)

// queueHost is queue.Host: the harness methods the queue reads, and the rest
// from the root.
type queueHost struct {
	sessionHost
	*harnesschoice.Harness
}

// CheckExtraUsage forwards to the budget, which owns the daily notice latch.
func (h queueHost) CheckExtraUsage(now time.Time) bool { return h.budget.CheckExtraUsage(now) }

// ContextTokens reads the agent's context count through the session chat's cache.
func (h queueHost) ContextTokens(harness, dir, conversationID, state string) int {
	if h.sessionChat == nil {
		return 0
	}
	_, tokens := h.sessionChat.ReportedModelAndContext(chat.Meta{
		Harness: harness, Dir: dir, ConversationID: conversationID, Status: wire.SessionStatus{State: state},
	})
	return tokens
}

// StampEpic forwards to the merger, which owns the epic stamps.
func (h queueHost) StampEpic(root queue.RootRef, epicPath string, keys ...string) {
	h.merger.StampEpic(root, epicPath, keys...)
}

// ClearHold takes the hold off the epic; the store maps an `-impl` epic to its Design.
func (h queueHost) ClearHold(root queue.RootRef) {
	members{h.Server}.clearHold(root.Project + ":" + root.Epic)
}

// Requeued replays the failures recovery skipped while root was removed.
func (h queueHost) Requeued(root queue.RootRef) { recoveryHost{h.Server}.Requeued(root) }

// members keeps the workspace members and holds in step with the epics, Designs
// and sessions they name. A type of its own, to keep Server under its method limit.
type members struct{ s *Server }

// clearHold unholds key when it is held, so an unheld key writes nothing.
func (m members) clearHold(key string) {
	if !m.s.workspaces.IsHeld(key) {
		return
	}
	if err := m.s.workspaces.Unhold(key); err != nil {
		slog.Warn("clear hold", "key", key, "err", err)
	}
}

// dropSessionMember forgets a chat's workspace when its session exits or is
// removed.
func (m members) dropSessionMember(id string) {
	if err := m.s.workspaces.Remove(id); err != nil {
		slog.Warn("drop session workspace member", "session", id, "err", err)
	}
}

// clearSessionStar unstars a removed chat. Exit does not call it: an Exited
// chat stays in the sidebar and keeps its star.
func (m members) clearSessionStar(id string) {
	if m.s.workspaces.IsStarred(id) {
		if err := m.s.workspaces.ClearStar(id); err != nil {
			slog.Warn("clear chat star", "session", id, "err", err)
		}
	}
}

// pruneEpicMembers drops the workspace members and holds of epics and Designs
// that no longer exist. A finished epic still exists, so it keeps its
// workspace, and so does one a promote has deleted and not yet created again.
// Session keys are left to dropSessionMember, and an epic of a
// project the index does not know yet is kept.
func (m members) pruneEpicMembers() {
	s := m.s
	err := s.workspaces.Prune(func(key string) bool {
		switch kind, id := workspaces.ClassifyDraftKey(key); kind {
		case workspaces.DesignDraft:
			return s.designs.Drafts.DraftExists(id)
		case workspaces.ChatDraft:
			return s.chatDrafts.Exists(id)
		}
		project, epic, ok := tickets.ParseEpicAddress(key)
		if !ok {
			return true
		}
		dir, _, known := s.idx.ProjectEpics(project)
		if !known {
			return true
		}
		if _, exists := (workspacesDirectory{s}).Epic(key); exists {
			return true
		}
		copied, err := promotecopy.Exists(dir, epic)
		return copied || err != nil
	})
	if err != nil {
		slog.Warn("prune workspace members", "err", err)
	}
}

// Workspaces is the workspace and hold store. Tests outside the package read
// their seams through here.
func (s *Server) Workspaces() *workspaces.Store { return s.workspaces }

// Sessions is the session Manager. Tests outside the package resolve held
// questions through here.
func (s *Server) Sessions() *sessions.Manager { return s.sessions }

// Prompt is the prompt code. Tests outside the package read the auto-queue
// seams through here.
func (s *Server) Prompt() *sessprompt.Prompt { return s.prompt }

// Harness is the server's harness choice. Tests outside the package read it
// through here.
func (s *Server) Harness() *harnesschoice.Harness { return s.harness }

// Limits is the usage limits and token poll. Tests outside the package read
// their seams through here.
func (s *Server) Limits() *limits.Limits { return s.limits }

// SessionCostOf is s's cost jump check, for tests that run it at a given time.
// A function, not a method, to stay under Server's method limit.
func SessionCostOf(s *Server) *sessioncost.Checker { return s.sessionCost }

// Budget is the daily spend budget. Tests outside the package read its seams
// through here.
func (s *Server) Budget() *budget.Budget { return s.budget }

// Recovery is the failure-recovery subsystem. Tests outside the package read
// its seams through here.
func (s *Server) Recovery() *srvrecovery.Recovery { return s.recovery }

// SettleReleasedRun stands in for the finish of a run whose gate was released:
// the pause release-gate left, if any, then the run is dropped. For tests.
func (s *Server) SettleReleasedRun(address string) {
	addr, _ := tickets.ParseAddress(address, tickets.AddressContext{})
	dir := filepath.Join(s.cfg.TicketStore, addr.Project)
	if run, ok := s.registry.RunOf(address); ok {
		s.recovery.PauseReleasedGate(dir, addr, filepath.Join(dir, addr.Epic, "issues", addr.ID+"-first.md"), run)
	}
	s.registry.Delete(address)
}

// Scheduler is the claim loop's watchdogs. Tests outside the package read their
// seams through here.
func (s *Server) Scheduler() *sched.Scheduler { return s.scheduler }

// WebUI is the web listener, for tests outside the package that switch what
// it serves (UseViteProxy, UseBuiltUI).
// A function, not a method: Server sits at its method limit.
func WebUI(s *Server) *web.Web { return s.web }

// InitiativeStarter starts Initiative sessions, for tests outside the package.
// A function for the same reason as WebUI.
func InitiativeStarter(s *Server) *startinitiative.Starter { return s.initiativeStarter }

// WebAuth is the web login gate, nil unless the web listener is bound. Tests
// outside the package read its seams through here.
func (s *Server) WebAuth() *webauth.Gate { return s.web.Gate() }
