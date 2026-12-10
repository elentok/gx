package designs

import (
	"strings"

	"github.com/elentok/gx/server/designs/promoter"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/sessions/prompt"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
)

// DesignEnded saves the numbers of the Design whose session ended, and starts a
// new session for it when it ended during Create tickets, logging why when it
// does not.
//
// It returns before the work is done: a New open stops the old session while it
// holds the map's open lock, so opening on the exit path would deadlock.
func (s *Designs) DesignEnded(ended sessions.Meta) {
	if project, epic, ok := strings.Cut(oneoff.EpicAddress(ended.Ticket), ":"); ok {
		s.stats.Stamp(project, epic)
	}
	if !s.resumeEnded {
		return
	}
	s.guards.GoSettle(func() {
		addr := oneoff.EpicAddress(ended.Ticket)
		id, reason, err := s.resumeDesign(addr, ended)
		switch {
		case err != nil:
			s.log.Warn("design not resumed", "map", addr, "session", ended.ID, "reason", err.Error())
		case reason != "":
			s.log.Info("design not resumed", "map", addr, "session", ended.ID, "reason", reason)
		default:
			s.log.Info("design resumed", "map", addr, "session", ended.ID, "new_session", id)
		}
	})
}

// resumeDesign opens the session that replaces ended. It returns the new
// session's id, or the reason nothing started.
func (s *Designs) resumeDesign(addr string, ended sessions.Meta) (id, reason string, err error) {
	switch {
	case ended.NoResume:
		return "", "gx stopped the session", nil
	case ended.AutoAdvanceOff:
		return "", "auto-advance is off", nil
	case ended.AutoSends >= prompt.MaxAutoSends:
		return "", "too many in a row", nil
	}
	project, epic, _ := strings.Cut(addr, ":")
	dir, _, msg := promoter.MapEpicDir(s.projects, project, epic)
	if msg != "" {
		return "", msg, nil
	}
	if loadDesignEpic(dir, epic).DesignStep != string(tickets.StepCreateTickets) {
		return "", "the step is not create-tickets", nil
	}
	req := wire.DesignOpenRequest{Epic: addr}
	sc := designLaunchCtx(req)
	sc.AutoSends = ended.AutoSends + 1
	sc.PrevDesignTicket = ended.DesignTicket
	res, existing, err := s.openEpicDesign(req, false, sc)
	switch {
	case err != nil:
		return "", "", err
	case res.Refused:
		return "", res.Message, nil
	case existing:
		return "", "the Design has a live session", nil
	}
	return res.Session.ID, "", nil
}
