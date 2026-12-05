package server

import (
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/designs"
	"github.com/elentok/gx/server/wire"
)

// designsDeps reads the fields the design code copies; call it once they are set.
func designsDeps(s *Server) designs.Deps {
	// A server with no home measures no Claude transcripts.
	home, err := config.DirsFrom(s.cfg.Env).Home()
	if err != nil && s.cfg.StampDesignStats {
		s.log.Warn("design stats: no home directory", "err", err)
	}
	return designs.Deps{
		StampStats: s.cfg.StampDesignStats, Home: home,
		Log: s.log, TicketStore: s.cfg.TicketStore, ConversationsDir: s.cfg.ConversationsDir,
		StateDir: s.cfg.StateDir, History: s.draftHistory, ForkHookDir: s.cfg.ForkHookDir,
		ResumeEnded: s.cfg.ResumeEndedDesigns,
		Idx:         s.idx, Projects: s.projects, Events: s.events, Guards: s.guards,
		Chat: s.chat, WebURL: s.WebURL, Workspaces: s.workspaces,
		// s.prompt is built after Designs, so it is read when the callback runs.
		OnBranch: func(project, epic string) { s.prompt.DesignReachedBranch(project, epic) },
		// s.initiativeStarter is built after Designs too.
		StartInitiative: func(project, slug string) wire.SessionResult { return s.initiativeStarter.Start(project, slug) },
	}
}

// Designs gives tests the design seams (LiveDesignSessionID, RebaseDesign).
func (s *Server) Designs() *designs.Designs { return s.designs }
