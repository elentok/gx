package sessions

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
)

// serveSessionWrite decodes the request, runs write and sends its result.
func serveSessionWrite[Req any](w http.ResponseWriter, r *http.Request, write func(Req) (wire.SessionResult, error)) {
	var req Req
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := write(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

func (rs *Resumer) SessionLinkWrite(w http.ResponseWriter, r *http.Request) {
	serveSessionWrite(w, r, rs.linkSession)
}

// linkSession sets the session's Session ticket, qualifying a bare address
// with the session's project, and marks it Design when the ticket is on a
// map epic. An existing Design flag stays: a new design session links to an
// epic Chart has not written yet.
func (rs *Resumer) linkSession(req wire.LinkSessionRequest) (wire.SessionResult, error) {
	if req.Ticket == "" {
		return Refusal(wire.ReasonSessionBadRequest, "a link needs a ticket address"), nil
	}
	dir, meta, res, err := rs.mg.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	ticket := req.Ticket
	if !strings.Contains(ticket, ":") {
		ticket = meta.Project + ":" + ticket
	}
	design := rs.mg.Maps.OnMapEpic(ticket)
	var info wire.SessionInfo
	if err := rs.mg.UpdateSessionMeta(dir, req.ID, func(m *Meta) bool {
		m.Ticket = ticket
		if design {
			m.Flow = tickets.FlowDesign
		}
		rs.mg.Conv.Record(m.ConvSession())
		info = m.Info()
		return true
	}); err != nil {
		return wire.SessionResult{}, err
	}
	return wire.SessionResult{Session: &info}, nil
}

func (rs *Resumer) SessionStepWrite(w http.ResponseWriter, r *http.Request) {
	serveSessionWrite(w, r, rs.reportSessionStep)
}

// reportSessionStep saves the Design step an agent says it is running,
// replacing any earlier report, and keeps the report in spend.db for good.
func (rs *Resumer) reportSessionStep(req wire.ReportStepRequest) (wire.SessionResult, error) {
	if err := tickets.CheckDesignStep(req.Step); err != nil {
		return Refusal(wire.ReasonSessionBadRequest, err.Error()), nil
	}
	dir, meta, res, err := rs.mg.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if meta.Status.State == wire.SessionExited {
		return Refusal(wire.ReasonSessionNotLive, fmt.Sprintf("session %s has exited", req.ID)), nil
	}
	var info wire.SessionInfo
	if err := spendstore.KeepStepReport(rs.mg.cfg.StateDir, req.ID, meta.ConversationID, req.Step); err != nil {
		return wire.SessionResult{}, err
	}
	if err := rs.mg.UpdateSessionMeta(dir, req.ID, func(m *Meta) bool {
		m.ReportedStep, m.ReportedTitle = req.Step, req.Title
		info = m.Info()
		return true
	}); err != nil {
		return wire.SessionResult{}, err
	}
	return wire.SessionResult{Session: &info}, nil
}
