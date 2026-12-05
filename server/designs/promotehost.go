package designs

import (
	"github.com/elentok/gx/server/designs/promoter"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/oneoff"
)

// promoteHost gives the Promoter its slice of Designs. It is a type of its own,
// so that slice adds no method to Designs.
type promoteHost struct {
	s *Designs
	// start is Deps.StartInitiative.
	start func(project, slug string) wire.SessionResult
}

func newPromoter(s *Designs, d Deps) *promoter.Promoter {
	return promoter.New(promoter.Deps{
		Log: d.Log, TicketStore: d.TicketStore, ConversationsDir: d.ConversationsDir,
		Idx: d.Idx, Projects: d.Projects, Events: d.Events, Workspaces: d.Workspaces,
		HookDir: d.ForkHookDir, Host: promoteHost{s: s, start: d.StartInitiative},
	})
}

func (h promoteHost) LockOpen(addr string) func() { return h.s.designOpens.lock(addr) }

func (h promoteHost) LockStats(addr string) func() { return h.s.stats.locks.lock(addr) }

func (h promoteHost) RemoveDesign(project, epic string) error {
	return h.s.forceRemoveDesign(project, epic)
}

func (h promoteHost) StartSession(project, slug string) wire.SessionResult {
	if h.start == nil {
		return wire.SessionResult{}
	}
	return h.start(project, slug)
}

func (h promoteHost) SessionDesign(id string) string {
	_, meta, res, err := h.s.sessions.SessionDir(id)
	if err != nil || res.Refused || !meta.IsDesign() {
		return ""
	}
	return oneoff.EpicAddress(meta.Ticket)
}

func (h promoteHost) StopSessions(addr string) (wire.SessionResult, error) {
	list, err := h.s.sessions.ListSessions()
	if err != nil {
		return wire.SessionResult{}, err
	}
	for _, in := range list {
		if !isLiveDesignSession(in, addr) {
			continue
		}
		res, err := h.s.sessions.Stopper.StopSessionNoResume(wire.SessionRequest{ID: in.ID})
		if err != nil || (res.Refused && res.Reason != wire.ReasonSessionNotLive) {
			return res, err
		}
	}
	return wire.SessionResult{}, nil
}
