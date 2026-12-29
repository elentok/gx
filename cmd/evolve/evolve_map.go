package evolve

import (
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Flags of a map and its rows. A map has no run log or metrics, so these replace
// the queue flags.
const (
	flagSpecRoundCap = "spec-round-cap"
	flagReReview     = "re-review"
	flagScopeChanged = "scope-changed"
	flagManyRounds   = "many-rounds"
	flagHuhCluster   = "huh-cluster"
)

// Thresholds of the map flags.
const (
	specRoundCap     = 2 // spec-round- tickets in the map
	manyRounds       = 3 // grilling rounds on one row, without the close round
	huhClusterTicket = 2 // Huh? answers on one row
	huhClusterMap    = 3 // Huh? answers across the map
)

// typeDesignSession is the row type of a Design session, which belongs to the
// map itself and not to a ticket. Part of the JSON contract.
const typeDesignSession = "design-session"

const (
	specRoundPrefix = "spec-round-"
	// The sections gx-design writes into the map's own body.
	reviewSection    = "Review findings"
	reReviewSection  = "Re-review findings"
	scopeChangedMark = "(stories/scope changed)"
)

// HuhCluster lists the Huh? questions of one row that sits in a cluster; the
// question text is the skill text that wrote it. Ticket is the row's id.
type HuhCluster struct {
	Ticket    string                  `json:"ticket"`
	Questions []conversations.HuhItem `json:"questions"`
}

// mapBodyFlags reads the map's own findings sections. The marker counts nowhere
// else, so a ticket that only quotes it fires nothing.
func mapBodyFlags(body string) []string {
	review, _ := ticketspec.SpecSection(body, reviewSection)
	reReview, reReviewed := ticketspec.SpecSection(body, reReviewSection)
	var flags []string
	if reReviewed {
		flags = append(flags, flagReReview)
	}
	if strings.Contains(review, scopeChangedMark) || strings.Contains(reReview, scopeChangedMark) {
		flags = append(flags, flagScopeChanged)
	}
	return flags
}

// applyMapFlags sets a map table's own flags, adds its Design session rows, fills
// its grilling columns, row flags and Huh? clusters from the epic's tickets and
// the conversation records, and orders the rows for the deep read.
func applyMapFlags(t evolveTarget, table *InputsTable, recs []conversations.Record) {
	table.MapFlags = mapBodyFlags(t.epic.Body)

	byID := map[string]tickets.Ticket{}
	specRounds := 0
	reachedCap := map[string]bool{} // the spec-round- tickets from the cap-th on
	for _, tk := range t.epic.Tickets {
		byID[tk.Identifier] = tk
		if isSpecRound(tk) {
			specRounds++
			reachedCap[tk.Identifier] = specRounds >= specRoundCap
		}
	}

	type stats struct {
		rounds, words int
		closeRounds   int // part of rounds; the many-rounds flag leaves them out
		huh           []conversations.HuhItem
		sessions      []string // records the rounds and Huh? answers were counted from
	}
	perTicket := map[string]*stats{}
	statsOf := func(id string) *stats {
		if perTicket[id] == nil {
			perTicket[id] = &stats{}
		}
		return perTicket[id]
	}
	var dedupe conversations.GrillingDedupe
	var candidates []recordItems
	epic := t.project + ":" + t.name
	for _, r := range recs {
		id, ok := strings.CutPrefix(r.Ticket, epic+"/")
		if r.Ticket == epic {
			id, ok = r.ID, true
			table.Rows = append(table.Rows, InputsRow{ID: id, Type: typeDesignSession, Sessions: []string{id}, Flags: []string{}})
		}
		if !ok {
			continue
		}
		s := statsOf(id)
		taken := dedupe.Take(r)
		candidates = append(candidates, recordItems{rec: r, items: taken})
		for _, it := range taken {
			s.words += it.Words
			if it.Questions > 0 {
				s.rounds++
			}
			if it.Shared {
				s.closeRounds++
			}
		}
		s.huh = append(s.huh, r.Huh...)
		// A fork that only repeats another record's items has none taken.
		if len(taken) > 0 || len(r.Huh) > 0 {
			s.sessions = append(s.sessions, r.ID)
		}
	}

	huhTotal := 0
	huhCount := map[string]int{}
	for i := range table.Rows {
		id := table.Rows[i].ID
		// The ticket log is the count of record; the record backs it up.
		huhCount[id] = max(table.Rows[i].Events[countHuh], len(statsOf(id).huh))
		huhTotal += huhCount[id]
	}

	for i := range table.Rows {
		row := &table.Rows[i]
		tk := byID[row.ID]
		s := statsOf(row.ID)
		row.GrillingRounds, row.Words = s.rounds, s.words
		add := func(cond bool, f string) {
			if cond {
				row.Flags = append(row.Flags, f)
			}
		}
		if isSpecRound(tk) {
			if id := askingSession(candidates, tk.CreatedAt); id != "" && !slices.Contains(row.Sessions, id) {
				row.Sessions = append(row.Sessions, id)
			}
		}
		for _, id := range s.sessions {
			if !slices.Contains(row.Sessions, id) {
				row.Sessions = append(row.Sessions, id)
			}
		}
		add(reachedCap[row.ID], flagSpecRoundCap)
		add(s.rounds-s.closeRounds >= manyRounds, flagManyRounds)
		cluster := huhCount[row.ID] > 0 && (huhCount[row.ID] >= huhClusterTicket || huhTotal >= huhClusterMap)
		add(cluster, flagHuhCluster)
		if cluster && len(s.huh) > 0 {
			table.HuhClusters = append(table.HuhClusters, HuhCluster{Ticket: row.ID, Questions: s.huh})
		}
	}

	// A map has no severity: the deep read takes flagged rows by rounds.
	sort.SliceStable(table.Rows, func(i, j int) bool {
		a, b := table.Rows[i], table.Rows[j]
		if flagged := len(a.Flags) > 0; flagged != (len(b.Flags) > 0) {
			return flagged
		}
		return a.GrillingRounds > b.GrillingRounds
	})
}

// recordItems is a record of the map or of one of its tickets with the grilling
// items left after the message-id dedupe.
type recordItems struct {
	rec   conversations.Record
	items []conversations.GrillingItem
}

// askingSession infers which record asked a spec round: gx-design closes the
// round's ticket after the fact, so the ticket records no session. It is the
// record holding the latest asked item at or before created. It is empty when
// there is none, or when a record whose rounds are not counted yet was recorded
// after that item and at or before created, as that record may be the asker.
func askingSession(cands []recordItems, created time.Time) string {
	if created.IsZero() {
		return ""
	}
	var best string
	var bestAt time.Time
	for _, c := range cands {
		for _, it := range c.items {
			if it.Questions > 0 && !it.At.IsZero() && !it.At.After(created) && it.At.After(bestAt) {
				best, bestAt = c.rec.ID, it.At
			}
		}
	}
	if best == "" {
		return ""
	}
	for _, c := range cands {
		if c.rec.Grilling == nil && c.rec.RecordedAt.After(bestAt) && !c.rec.RecordedAt.After(created) {
			return ""
		}
	}
	return best
}

// printMapFlags prints the map's own flags, or nothing when it has none.
func printMapFlags(w io.Writer, table InputsTable) error {
	if len(table.MapFlags) == 0 {
		return nil
	}
	_, err := fmt.Fprintf(w, "map flags: %s\n", strings.Join(table.MapFlags, ","))
	return err
}

// printHuhClusters lists each clustered row's Huh? question text.
func printHuhClusters(w io.Writer, table InputsTable) error {
	for _, c := range table.HuhClusters {
		if _, err := fmt.Fprintf(w, "huh-cluster %s:\n", c.Ticket); err != nil {
			return err
		}
		for _, q := range c.Questions {
			if _, err := fmt.Fprintf(w, "  - %s\n", strings.Join(strings.Fields(q.Question), " ")); err != nil {
				return err
			}
		}
	}
	return nil
}

// isSpecRound reports whether tk is a spec-round ticket, named by its slug.
func isSpecRound(tk tickets.Ticket) bool {
	_, slug, _ := strings.Cut(filepath.Base(tk.Path), "-")
	return strings.HasPrefix(slug, specRoundPrefix)
}
