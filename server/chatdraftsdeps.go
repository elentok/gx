package server

import (
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/chatdrafts/draftworktree"
	"github.com/elentok/gx/server/wire"
)

// addWorktree is the one way to make a new worktree: the draft Start and
// `gx worktrees add` both call it, so the folder rule and the taken-name check
// live once.
func addWorktree(s *Server) draftworktree.AddFunc {
	return draftworktree.AddUnused(s.projects, s.sessions.AddSessionWorktree)
}

// newChatDrafts builds the chat draft routes' state. It is a free function so
// Server gains no method.
func newChatDrafts(s *Server) *chatdrafts.ChatDrafts {
	return chatdrafts.NewChatDrafts(chatdrafts.Deps{
		Log: s.log, StateDir: s.cfg.StateDir, History: s.draftHistory, TicketStore: s.cfg.TicketStore, Events: s.events,
		Projects: s.projects, Workspaces: s.workspaces,
		Sessions:           func() ([]wire.SessionInfo, error) { return s.sessions.ListSessions() },
		CreateChat:         s.sessions.CreateWebSession,
		AddWorktree:        addWorktree(s),
		ForkHookDir:        s.cfg.ForkHookDir,
		ClaudeStartRefusal: s.sessions.ClaudeStartRefusal,
		RemoveWorktree: func(project, name, path string) (bool, error) {
			return draftworktree.Remove(s.projects, project, name, path)
		},
	})
}
