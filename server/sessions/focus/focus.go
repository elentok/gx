// Package focus tracks which clients are connected and what they have on screen.
package focus

import (
	"cmp"
	"sync"

	"github.com/elentok/gx/server/wire"
)

// FocusReports holds the latest report of each connected TUI.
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

// Connected reports whether the client has an open event stream.
func (f *FocusReports) Connected(client string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.streams[client] > 0
}

// ReportOutcome is what Report did with a report.
type ReportOutcome int

const (
	ReportApplied ReportOutcome = iota
	ReportNotConnected
	ReportStale
)

// Report saves r, unless its client has no open stream or r is a web report
// older than the last one applied.
func (f *FocusReports) Report(r wire.FocusReport) ReportOutcome {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.streams[r.Client] == 0 {
		return ReportNotConnected
	}
	if r.Web && r.Seq != 0 {
		if r.Seq < f.seqs[r.Client] {
			return ReportStale
		}
		f.seqs[r.Client] = r.Seq
	}
	if r.Tab {
		if r.Web {
			f.visible[r.Client] = r.Focused
		}
		return ReportApplied
	}
	f.reports[r.Client] = r
	// Web reports never move the click target.
	if r.Focused && !r.Web {
		f.lastFocused = r.Client
		f.lastTerm = cmp.Or(r.TermProgram, f.lastTerm)
	}
	return ReportApplied
}

// WatchedSession is the session whose subagent activity the client's focused web
// page shows (FocusReport.Card).
func (f *FocusReports) WatchedSession(client string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	// A report exists only while its client has an open stream.
	r := f.reports[client]
	if !r.Web || !r.Focused || !r.Card || r.Session == "" {
		return "", false
	}
	return r.Session, true
}

// FocusedClient is the most recently focused TUI, or empty when it has
// disconnected.
func (f *FocusReports) FocusedClient() string {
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
	f.Report(wire.FocusReport{Client: client, Focused: visible, Tab: true, Web: true})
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
