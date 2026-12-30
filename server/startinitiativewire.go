package server

import (
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketgit"
)

// initiativeHost is the Server as the Initiative session starter sees it.
type initiativeHost struct{ sessionHost }

func (h initiativeHost) Epics(project string) ([]tickets.Epic, error) {
	// An Initiative written a moment ago is not in the last scan.
	if err := h.idx.Refresh(); err != nil {
		h.log.Warn("refresh index before starting an initiative session", "project", project, "err", err)
	}
	return h.projects.Epics(project)
}

func (h initiativeHost) ArchivedEpics(project string) ([]tickets.Epic, error) {
	dir, err := h.projects.Dir(project)
	if err != nil {
		return nil, err
	}
	return tickets.LoadArchivedMeta(dir)
}

func (h initiativeHost) SessionMetas() ([]sessions.Meta, error) {
	return h.sessions.ListSessionMetas()
}

func (h initiativeHost) LaunchHarness(project string) string {
	return h.projects.LaunchHarness(project)
}

func (h initiativeHost) TrunkCheckout(project string) string {
	return ticketgit.TrunkCheckout(h.cfg.TicketStore, project)
}

func (h initiativeHost) CreateSession(req wire.CreateSessionRequest, initiative, step string, milestone int) (wire.SessionResult, error) {
	return h.sessions.CreateSession(req, sessions.SessionCtx{Initiative: initiative, InitiativeStep: step, InitiativeMilestone: milestone})
}

func (h initiativeHost) Workspace(key string) string { return h.workspaces.Workspace(key) }

func (h initiativeHost) SetMember(key, workspace string) error {
	return h.workspaces.SetMember(key, workspace)
}

func (h initiativeHost) Changed(address string) {
	h.events.Publish(wire.EventTicketChanged, address)
}
