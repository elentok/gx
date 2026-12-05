package server

import (
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/ticketgit"
)

// initiativeHost is the Server as the Initiative session starter sees it.
type initiativeHost struct{ sessionHost }

func (h initiativeHost) LaunchHarness(project string) string {
	return h.projects.LaunchHarness(project)
}

func (h initiativeHost) TrunkCheckout(project string) string {
	return ticketgit.TrunkCheckout(h.cfg.TicketStore, project)
}

func (h initiativeHost) CreateSession(req wire.CreateSessionRequest, initiative string) (wire.SessionResult, error) {
	return h.sessions.CreateSession(req, sessions.SessionCtx{Initiative: initiative})
}

func (h initiativeHost) Workspace(key string) string { return h.workspaces.Workspace(key) }

func (h initiativeHost) SetMember(key, workspace string) error {
	return h.workspaces.SetMember(key, workspace)
}
