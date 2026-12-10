package sessions

import (
	"strings"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
)

// DesignClaim is the map ticket gx claimed for a Design's next run.
type DesignClaim struct {
	ID string
	// Type is the ticket's type: research, grilling or prototype.
	Type string
}

// WaitsForPerson reports whether a run on the ticket stops to wait for the
// person. Only a research ticket runs to its end alone.
func (c DesignClaim) WaitsForPerson() bool {
	return c.Type != string(schema.TypeResearch)
}

// ClaimDesignTicket picks the map ticket the next run of a Design resolves and
// claims it, so its claimed_at is always set. ok is false when the map is not
// at a step that resolves tickets (no Destination yet, an unconfirmed
// Destination, past Branch) or no ticket is ready; that run then detects its
// own step. prev is the ticket this session claimed last: a run that ended
// without closing it gets it again, so no claim is orphaned. held lists the
// claims a live session may hold; any other claim is stale and is handed to
// this run before an open ticket.
func (me *MapEpics) ClaimDesignTicket(mapAddr, prev string, held ClaimHolders) (c DesignClaim, ok bool, err error) {
	dir, ok, err := me.epicDir(mapAddr)
	if err != nil || !ok {
		return DesignClaim{}, false, err
	}
	unlock, err := ticketmove.LockEpic(dir)
	if err != nil {
		return DesignClaim{}, false, err
	}
	defer unlock()
	e := tickets.LoadEpicAt(dir)
	if !resolvesTickets(e) {
		return DesignClaim{}, false, nil
	}
	t, ok := nextDesignTicket(e, prev, held)
	if !ok {
		return DesignClaim{}, false, nil
	}
	c = DesignClaim{ID: t.Identifier, Type: t.Type}
	if t.Status == string(schema.StatusClaimed) {
		return c, true, nil
	}
	err = schema.UpdateTicket(t.Path, func(st *schema.Ticket) { st.Status = schema.StatusClaimed })
	if err != nil {
		return DesignClaim{}, false, err
	}
	return c, true, nil
}

// resolvesTickets reports whether a run of map e would resolve map tickets:
// it is charted, its Destination is confirmed, and it is before Branch.
func resolvesTickets(e tickets.Epic) bool {
	step := tickets.DesignStep(e.DesignStep)
	return e.IsMap && !e.DestinationUnconfirmed &&
		strings.TrimSpace(schema.Section(e.Body, "Destination")) != "" &&
		step != tickets.StepBranch && step != tickets.StepDone
}

// ClaimHolders says which claimed map tickets a live session may hold. A
// claimed ticket that no live session may hold is stale: its session exited,
// or saving the session failed after the pick.
type ClaimHolders struct {
	// All is set while another live Design session runs on the map. Its run
	// may claim more than the ticket on its meta, so every claim may be its.
	All bool
	// IDs are the map tickets live sessions name.
	IDs map[string]bool
}

func (h ClaimHolders) holds(id string) bool { return h.All || h.IDs[id] }

// nextDesignTicket is prev while it is still claimed and no live session holds
// it, else the lowest stale claim, else the lowest open, unblocked ticket. A
// ticket waiting for the Person's probe output is left for the run's own
// detection, which asks again.
func nextDesignTicket(e tickets.Epic, prev string, held ClaimHolders) (tickets.Ticket, bool) {
	var stale, next *tickets.Ticket
	lower := func(t tickets.Ticket, than *tickets.Ticket) bool {
		return than == nil || t.Number < than.Number || (t.Number == than.Number && t.Identifier < than.Identifier)
	}
	for i, t := range e.Tickets {
		if t.Status == string(schema.StatusClaimed) && !held.holds(t.Identifier) {
			if prev != "" && t.Identifier == prev {
				return t, true
			}
			if schema.Section(t.Body, "Waiting for the Person") == "" && lower(t, stale) {
				stale = &e.Tickets[i]
			}
			continue
		}
		if e.RenderedStatus(t) != tickets.StatusOpen || schema.Section(t.Body, "Waiting for the Person") != "" {
			continue
		}
		if lower(t, next) {
			next = &e.Tickets[i]
		}
	}
	switch {
	case stale != nil:
		return *stale, true
	case next != nil:
		return *next, true
	}
	return tickets.Ticket{}, false
}

// claimHolders lists the map tickets that live sessions other than self may
// hold on the map at mapAddr. A session is live until its meta records an
// exit. An unreadable session list counts every claim as held, so a pick never
// takes a ticket from a live session.
func (mg *Manager) claimHolders(mapAddr, self string) ClaimHolders {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		mg.log.Warn("design run: list sessions for map claims", "map", mapAddr, "err", err)
		return ClaimHolders{All: true}
	}
	h := ClaimHolders{IDs: map[string]bool{}}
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
		prompt, claimed = rs.mg.designTicketPrompt(m, chat.TicketEpic(m.Ticket))
		return claimed
	})
	if !claimed {
		return action
	}
	out := append([]string(nil), action...)
	out[len(out)-1] = prompt
	return out
}
