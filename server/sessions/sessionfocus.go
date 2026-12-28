package sessions

import (
	"encoding/json"
	"net/http"

	"github.com/elentok/gx/server/sessions/focus"
	"github.com/elentok/gx/server/wire"
)

// FocusReports lives in focus.
type FocusReports = focus.FocusReports

// NewFocusReports returns an empty FocusReports.
var NewFocusReports = focus.NewFocusReports

func (p *PageWatches) SessionFocusWrite(w http.ResponseWriter, r *http.Request) {
	p.focusWrite(w, r, false)
}

// SessionFocusWriteWeb is sessionFocusWrite for the web mux: the report is a
// web tab's.
func (p *PageWatches) SessionFocusWriteWeb(w http.ResponseWriter, r *http.Request) {
	p.focusWrite(w, r, true)
}

func (p *PageWatches) focusWrite(w http.ResponseWriter, r *http.Request, web bool) {
	var req wire.FocusReport
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Web = web
	res, err := p.reportFocus(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// reportFocus saves a TUI's focus report; a focused TUI viewing a session
// reads it.
func (p *PageWatches) reportFocus(req wire.FocusReport) (wire.SessionResult, error) {
	mg := p.mg
	if req.Client == "" {
		return Refusal(wire.ReasonSessionBadRequest, "a focus report needs a client"), nil
	}
	if req.Tab {
		req.Session, req.Card = "", false
	}
	if req.Session != "" {
		if _, _, res, err := mg.SessionDir(req.Session); res.Refused || err != nil {
			return res, err
		}
	}
	switch p.focus.Report(req) {
	case focus.ReportNotConnected:
		return Refusal(wire.ReasonFocusNotConnected, "client "+req.Client+" has no open event stream"), nil
	case focus.ReportStale:
		return wire.SessionResult{}, nil
	}
	p.syncCardWatch(req.Client)
	if !req.Focused || req.Session == "" {
		return wire.SessionResult{}, nil
	}
	return mg.MarkSessionRead(wire.SessionRequest{ID: req.Session})
}

// FocusSession asks the most recently focused TUI to show the session. With no
// TUI connected it does nothing: the banner click has already brought the
// terminal forward.
func (mg *Manager) FocusSession(req wire.SessionRequest) (wire.SessionResult, error) {
	_, meta, res, err := mg.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	info := meta.Info()
	client := mg.Pages.focus.FocusedClient()
	if client != "" {
		mg.events.PublishEvent(wire.Event{Type: wire.EventSessionFocus, Address: req.ID, Client: client})
	}
	return wire.SessionResult{Session: &info, Client: client}, nil
}

// MarkSessionRead clears the session's Unread.
func (mg *Manager) MarkSessionRead(req wire.SessionRequest) (wire.SessionResult, error) {
	dir, _, res, err := mg.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	var info wire.SessionInfo
	if err := mg.UpdateSessionMeta(dir, req.ID, func(m *Meta) bool {
		changed := m.Unread != wire.SessionUnread{}
		m.Unread = wire.SessionUnread{}
		info = m.Info()
		return changed
	}); err != nil {
		return wire.SessionResult{}, err
	}
	return wire.SessionResult{Session: &info}, nil
}
