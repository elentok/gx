package server

import (
	"context"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/smalltaskpass"
	"github.com/elentok/gx/server/wire"
)

// tokenHost is limits.TokenHost: what the token poll reads from the root.
type tokenHost struct{ s *Server }

func (h tokenHost) Snapshot() wire.Snapshot { return h.s.idx.Snapshot() }

func (h tokenHost) OnMapEpic(address string) bool { return h.s.sessions.Maps.OnMapEpic(address) }

func (h tokenHost) BudgetIteration(address string) (wire.IterationInfo, bool) {
	return h.s.budget.Iteration(address)
}

func (h tokenHost) MigrationsDone() <-chan struct{} { return h.s.migrator.Done() }

func (h tokenHost) Sessions() ([]limits.InteractiveSession, error) {
	metas, err := h.s.sessions.ListSessionMetas()
	if err != nil {
		return nil, err
	}
	out := make([]limits.InteractiveSession, len(metas))
	for i, m := range metas {
		out[i] = limits.InteractiveSession{
			ID: m.ID, Harness: m.Harness, Project: m.Project, Dir: m.Dir, Ticket: m.Ticket, Flow: m.Flow,
			ConversationID: m.ConversationID, Stopped: m.Stopped, Exit: m.Exit,
		}
	}
	return out, nil
}

func newSmallTaskPass(s *Server) *smalltaskpass.Pass {
	return smalltaskpass.New(smalltaskpass.Config{
		StateDir: s.cfg.StateDir, Env: s.cfg.Env, Interval: s.cfg.TokenPollInterval,
		Sessions: s.sessions.ListSessionMetas, Log: s.log,
		CodexHome: s.projects.CodexHome, ConversationsDir: s.cfg.ConversationsDir,
	})
}

// startSmallTaskPass runs the pass until ctx ends; the channel closes then.
func startSmallTaskPass(ctx context.Context, s *Server) chan struct{} {
	done := make(chan struct{})
	go func() { defer close(done); s.smallTasks.Run(ctx, s.migrator.Done()) }()
	return done
}

// SmallTaskPassOf is s's Small task measure pass, for tests that run one pass. A
// function, not a method, to stay under Server's method limit.
func SmallTaskPassOf(s *Server) *smalltaskpass.Pass { return s.smallTasks }

// ResumerOf is s's session resumer, for tests that drive a restart directly. A
// function, not a method, to stay under Server's method limit.
func ResumerOf(s *Server) *sessions.Resumer { return s.resumer }
