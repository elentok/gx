package sessions

import (
	"strings"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/mapepics"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets/oneoff"
)

// claimHolders lists the map tickets that live sessions other than self may
// hold on the map at mapAddr. A session is live until its meta records an
// exit. An unreadable session list counts every claim as held, so a pick never
// takes a ticket from a live session.
func (mg *Manager) claimHolders(mapAddr, self string) mapepics.ClaimHolders {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		mg.log.Warn("design run: list sessions for map claims", "map", mapAddr, "err", err)
		return mapepics.ClaimHolders{All: true}
	}
	h := mapepics.ClaimHolders{IDs: map[string]bool{}}
	for _, m := range metas {
		if m.ID == self || m.Status.State == wire.SessionExited {
			continue
		}
		for _, addr := range []string{m.Ticket, m.FixOf} {
			if epic, id, ok := strings.Cut(addr, "/"); ok && epic == mapAddr {
				h.IDs[id] = true
			}
		}
		if m.IsDesign() && oneoff.EpicAddress(m.Ticket) == mapAddr {
			h.All = true
		}
	}
	return h
}

// designTicketPrompt claims the ticket the next run of the Design session
// resolves, records it on meta, and returns the skill command that starts the
// run on it, naming the map as epic (the form the caller's plain command uses).
// ok is false when no ticket was claimed, so the caller keeps its plain
// `/gx-design <epic>` command. The caller saves meta.
//
// A run on a ticket that does not wait for the person (research) is not
// counted as an auto-send: the send that starts it is taken back off
// AutoSends, so a stretch of research tickets does not reach MaxAutoSends.
// A send the person made left AutoSends at 0, so there is nothing to take off.
func (mg *Manager) designTicketPrompt(meta *Meta, epic string) (string, bool) {
	if !meta.IsDesign() {
		return "", false
	}
	c, ok, err := mg.Maps.ClaimDesignTicket(meta.Ticket, meta.DesignTicket, mg.claimHolders(meta.Ticket, meta.ID))
	if err != nil {
		mg.log.Warn("design run: claim map ticket", "session", meta.ID, "map", meta.Ticket, "err", err)
		return "", false
	}
	if !ok {
		return "", false
	}
	meta.DesignTicket = c.ID
	if !c.WaitsForPerson() && meta.AutoSends > 0 {
		meta.AutoSends--
	}
	return harness.SkillCommand(meta.Harness, "gx-design", epic+"/"+c.ID), true
}

// withDesignTicket is a Design Continue's action with its skill command
// replaced by one that names the ticket gx just claimed for the run. Any other
// action, or a Continue with no ticket to claim, comes back unchanged.
func (rs *Resumer) withDesignTicket(dir string, meta Meta, action []string) []string {
	if len(action) == 0 || !meta.IsDesign() {
		return action
	}
	var prompt string
	var claimed bool
	rs.mg.UpdateSessionMetaOrWarn(dir, meta.ID, func(m *Meta) bool {
		prompt, claimed = rs.mg.designTicketPrompt(m, chat.TicketMap(m.Ticket))
		return claimed
	})
	if !claimed {
		return action
	}
	out := append([]string(nil), action...)
	out[len(out)-1] = prompt
	return out
}
