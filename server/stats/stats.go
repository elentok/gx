// Package stats is the stats read model behind GET /v1/stats: throughput,
// friction, cost and grilling over a day range, built from the ticket store,
// the conversation records and the token ledger.
package stats

import (
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/stats/smalltasks"
	"github.com/elentok/gx/server/wire"
	spendwire "github.com/elentok/gx/server/wire/spendlimit"
	"github.com/elentok/gx/server/wire/statspage"
	"github.com/elentok/gx/tickets/ticketmigrate"
	"github.com/elentok/gx/tokenledger"
)

// Ledger is the token ledger as the cost chart reads it.
type Ledger interface {
	Range(from, to string) (rows []tokenledger.Row, firstRebuilt, firstLive string, err error)
}

// Burns gives the limit-burn series and the Claude spend block.
type Burns interface {
	BurnStats(win limits.StatsWindow, now time.Time) statspage.StatsLimitBurns
	SpendStats(win limits.StatsWindow, now time.Time) spendwire.StatsSpend
}

// MapEpics tells whether a ticket address is on a map epic. The root
// implements it until sessions move out.
type MapEpics interface {
	OnMapEpic(address string) bool
}

// Deps is what the stats read model needs from the root.
type Deps struct {
	TicketStore      string
	ConversationsDir string
	Tokens           Ledger
	Burns            Burns
	MapEpics         MapEpics
	WebPerf          WebPerf
	Rest             RestRecords
	Pins             *Pins
	// Readings and StateDir feed the Spend read: limit readings and spend.db.
	Readings SpendReadings
	StateDir string
	// Home (the user's home, whose .claude holds the transcripts) and CodexDir
	// are where the session names read harness titles from.
	Home, CodexDir string
	// Dirs locates the data dir that holds the check records.
	Dirs config.Dirs
}

// Stats serves the stats payload.
type Stats struct {
	Deps
	// epics keeps each epic loaded until it changes; buildStats only reads them.
	epics *ticketmigrate.StoreCache
	// namer names the session rows of the Spend sessions read; nil is the
	// fallback label.
	namer sessionNamer
}

// New builds the stats read model.
func New(d Deps) *Stats {
	epics := ticketmigrate.NewStoreCache()
	return &Stats{Deps: d, epics: epics, namer: newNameResolver(epics, d)}
}

var statsRanges = []int{statspage.StatsRangeTwoWeeks, statspage.StatsRangeMonth, statspage.StatsRangeQuarter}

func (s *Stats) read(w http.ResponseWriter, r *http.Request) {
	n := statspage.StatsDefaultRange
	if raw := r.URL.Query().Get("range"); raw != "" {
		var err error
		if n, err = strconv.Atoi(raw); err != nil || !slices.Contains(statsRanges, n) {
			http.Error(w, "range must be 14, 30 or 90", http.StatusBadRequest)
			return
		}
	}
	includeDev := false
	switch r.URL.Query().Get("include_dev") {
	case "":
	case "true":
		includeDev = true
	default:
		http.Error(w, "include_dev must be true", http.StatusBadRequest)
		return
	}
	project := r.URL.Query().Get("project")
	all, err := s.epics.Load(s.TicketStore)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	recs, err := conversations.List(s.ConversationsDir)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	recs = slices.DeleteFunc(recs, conversations.Record.IsSession)
	now := time.Now().In(time.Local)
	win := limits.NewStatsWindow(n, now)
	led, err := s.readCostLedger(win)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	out := buildStats(statsInput{
		Epics: all, Window: win, Project: project, Ledger: led,
		Records: recs, IsDesign: s.MapEpics.OnMapEpic, Burn: s.Burns.BurnStats(win, now),
		Spend: s.Burns.SpendStats(win, now),
	})
	var sp spendRead
	if out.TokensSpend, sp, err = s.readTokenSpend(win, project); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if out.Throughput.SmallTasks, err = smalltasks.Read(s.StateDir, win, project); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// One spend.db read (about 150 ms at 90 days) feeds both cards.
	if out.ClaudeUsage, err = sp.claudeUsage(win, project); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if out.WebPerformance, err = buildWebPerformance(s.WebPerf, win, includeDev); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if out.MentalHealth, err = buildMentalHealth(s.Rest, win); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if out.Checks, err = buildChecks(s.Dirs, s.TicketStore, project, win); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, out)
}
