package server

import (
	"slices"

	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/tickets/ticketmove"
)

// projectChatHost is the Server as the start of a project's chat sees it.
type projectChatHost struct{ sessionHost }

func (h projectChatHost) ProjectDir(project string) (string, error) { return h.projects.Dir(project) }
func (h projectChatHost) LaunchHarness(project string) string {
	return h.projects.LaunchHarness(project)
}
func (h projectChatHost) TrunkCheckout(project string) string {
	return ticketgit.TrunkCheckout(h.cfg.TicketStore, project)
}

func (h projectChatHost) CreateSession(req wire.CreateSessionRequest) (wire.SessionResult, error) {
	return h.sessions.CreateSession(req, sessions.SessionCtx{})
}

// startDesignHost is the Server as Start Design sees it.
type startDesignHost struct{ projectChatHost }

func (h startDesignHost) Epics(project string) ([]tickets.Epic, error) {
	return h.projects.Epics(project)
}
func (h startDesignHost) ConversationsDir() string { return h.cfg.ConversationsDir }

// Active refuses a ticket in the queue. It does not look at running
// iterations, which the CLI check also reads.
func (h startDesignHost) Active(a tickets.Address) error {
	if h.queued(a) {
		return refusal(a)
	}
	return nil
}

// refuseActive refuses a ticket that is queued or has a live iteration, the
// server's own answer to the CLI's check.
func (s *Server) refuseActive(a tickets.Address) error {
	if _, live := s.registry.RunOf(a.String()); live || s.queued(a) {
		return refusal(a)
	}
	return nil
}

func (s *Server) queued(a tickets.Address) bool {
	return slices.ContainsFunc(s.queue.List(), func(i wire.QueueItem) bool { return i.Address == a.String() })
}

func refusal(a tickets.Address) error {
	return ticketmove.MoveRefusal(tickets.CodeMoveActive, "ticket %s is queued or live on the server", a)
}
