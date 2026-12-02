package server

import "github.com/elentok/gx/server/designs"

// designsDeps reads the fields the design code copies; call it once they are set.
func designsDeps(s *Server) designs.Deps {
	return designs.Deps{
		Log: s.log, TicketStore: s.cfg.TicketStore, ConversationsDir: s.cfg.ConversationsDir,
		StateDir: s.cfg.StateDir, History: s.draftHistory, ForkHookDir: s.cfg.ForkHookDir,
		ResumeEnded: s.cfg.ResumeEndedDesigns,
		Idx:         s.idx, Projects: s.projects, Events: s.events, Guards: s.guards,
		Chat: s.chat, WebURL: s.WebURL, Workspaces: s.workspaces,
		// s.prompt is built after Designs, so it is read when the callback runs.
		OnBranch: func(project, epic string) { s.prompt.DesignReachedBranch(project, epic) },
	}
}

// Designs gives tests the design seams (LiveDesignSessionID, RebaseDesign).
func (s *Server) Designs() *designs.Designs { return s.designs }
