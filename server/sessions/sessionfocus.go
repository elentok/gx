package sessions

import (
	"cmp"
	"encoding/json"
	"net/http"
	"sync"

	"github.com/elentok/gx/server/wire"
)

// focusReports holds the latest report of each connected TUI.
type FocusReports struct {
	mu sync.Mutex
	// streams counts each client's open event streams; a reconnect can
	// overlap the stream it replaces.
	streams map[string]int
	reports map[string]wire.FocusReport
	// visible is each web tab's visibility, from its tab-level reports.
	visible map[string]bool
	// seqs is each client's last applied report number. It outlives the
	// client's streams, so a late report cannot win after a reconnect.
	seqs map[string]int64
	// lastFocused is the client focused most recently; banner clicks go to it.
	lastFocused string
	// lastTerm outlives its client's disconnect, so a banner sent with no TUI
	// still activates the terminal the person last used.
	lastTerm string
	// OnGone is told a client whose last stream closed. Set before serving.
	OnGone func(client string)
}

func NewFocusReports() *FocusReports {
	return &FocusReports{streams: map[string]int{}, reports: map[string]wire.FocusReport{}, visible: map[string]bool{}, seqs: map[string]int64{}}
}

func (f *FocusReports) Connect(client string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.streams[client]++
}

// Disconnect drops the client's report with its last stream.
func (f *FocusReports) Disconnect(client string) {
	f.mu.Lock()
	if f.streams[client]--; f.streams[client] > 0 {
		f.mu.Unlock()
		return
	}
	delete(f.streams, client)
	delete(f.reports, client)
	delete(f.visible, client)
	gone := f.OnGone
	f.mu.Unlock()
	if gone != nil {
		gone(client)
	}
}

// connected reports whether the client has an open event stream.
func (f *FocusReports) connected(client string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.streams[client] > 0
}

type reportOutcome int

const (
	reportApplied reportOutcome = iota
	reportNotConnected
	reportStale
)

// report saves r, unless its client has no open stream or r is a web report
// older than the last one applied.
func (f *FocusReports) report(r wire.FocusReport) reportOutcome {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.streams[r.Client] == 0 {
		return reportNotConnected
	}
	if r.Web && r.Seq != 0 {
		if r.Seq < f.seqs[r.Client] {
			return reportStale
		}
		f.seqs[r.Client] = r.Seq
	}
	if r.Tab {
		if r.Web {
			f.visible[r.Client] = r.Focused
		}
		return reportApplied
	}
	f.reports[r.Client] = r
	// Web reports never move the click target.
	if r.Focused && !r.Web {
		f.lastFocused = r.Client
		f.lastTerm = cmp.Or(r.TermProgram, f.lastTerm)
	}
	return reportApplied
}

// watchedSession is the session whose subagent activity the client's focused web
// page shows (FocusReport.Card).
func (f *FocusReports) watchedSession(client string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// A report exists only while its client has an open stream.
	r := f.reports[client]
	if !r.Web || !r.Focused || !r.Card || r.Session == "" {
		return "", false
	}
	return r.Session, true
}

// focusedClient is the most recently focused TUI, or empty when it has
// disconnected.
func (f *FocusReports) focusedClient() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, connected := f.reports[f.lastFocused]; !connected {
		return ""
	}
	return f.lastFocused
}

// ClickTarget is the terminal of the most recently focused TUI and whether
// that TUI is still connected.
func (f *FocusReports) ClickTarget() (termProgram string, connected bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, connected = f.reports[f.lastFocused]
	return f.lastTerm, connected
}

// OnScreen reports whether a focused TUI or web tab has the session on screen.
func (f *FocusReports) OnScreen(session string) bool {
	return f.anyFocused(session, false)
}

// WebOnScreen reports whether a visible web tab has the session on screen.
func (f *FocusReports) WebOnScreen(session string) bool {
	return f.anyFocused(session, true)
}

// SetTabVisible records a connected web tab's visibility, as its tab-level report does. For tests of
// code that reads AnyWebVisible.
func (f *FocusReports) SetTabVisible(client string, visible bool) {
	f.Connect(client)
	f.report(wire.FocusReport{Client: client, Focused: visible, Tab: true, Web: true})
}

// AnyWebVisible reports whether any connected web tab is visible, on any page.
func (f *FocusReports) AnyWebVisible() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for client, v := range f.visible {
		if v && f.streams[client] > 0 {
			return true
		}
	}
	return false
}

func (f *FocusReports) anyFocused(session string, webOnly bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.reports {
		if r.Focused && r.Session == session && (r.Web || !webOnly) {
			return true
		}
	}
	return false
}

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
	switch p.focus.report(req) {
	case reportNotConnected:
		return Refusal(wire.ReasonFocusNotConnected, "client "+req.Client+" has no open event stream"), nil
	case reportStale:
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
	client := mg.Pages.focus.focusedClient()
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
