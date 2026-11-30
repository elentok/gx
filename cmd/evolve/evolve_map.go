package evolve

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
)

// Flags of a map's rows. A map has no run log or metrics, so these replace the
// queue flags.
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
	manyRounds       = 3 // grilling rounds on one row
	huhClusterTicket = 2 // Huh? answers on one row
	huhClusterMap    = 3 // Huh? answers across the map
)

// typeDesignSession is the row type of a Design session, which belongs to the
// map itself and not to a ticket. Part of the JSON contract.
const typeDesignSession = "design-session"

const (
	specRoundPrefix  = "spec-round-"
	reReviewHeading  = "## Re-review findings"
	scopeChangedMark = "(stories/scope changed)"
)

// HuhCluster lists the Huh? questions of one row that sits in a cluster; the
// question text is the skill text that wrote it. Ticket is the row's id.
type HuhCluster struct {
	Ticket    string                  `json:"ticket"`
	Questions []conversations.HuhItem `json:"questions"`
}

// applyMapFlags adds a map table's Design session rows, fills its grilling
// columns, flags and Huh? clusters from the epic's tickets and the conversation
// records, and orders the rows for the deep read.
func applyMapFlags(t evolveTarget, table *InputsTable, recs []conversations.Record) {
	byID := map[string]tickets.Ticket{}
	specRounds := 0
	for _, tk := range t.epic.Tickets {
		byID[tk.Identifier] = tk
		if isSpecRound(tk) {
			specRounds++
		}
	}

	type stats struct {
		rounds, words int
		huh           []conversations.HuhItem
	}
	perTicket := map[string]*stats{}
	statsOf := func(id string) *stats {
		if perTicket[id] == nil {
			perTicket[id] = &stats{}
		}
		return perTicket[id]
	}
	seen := map[string]bool{} // an item's message id counts once across records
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
		for _, it := range r.Grilling {
			if seen[it.MessageID] {
				continue
			}
			seen[it.MessageID] = true
			s.words += it.Words
			if it.Questions > 0 {
				s.rounds++
			}
		}
		s.huh = append(s.huh, r.Huh...)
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
		add(specRounds >= specRoundCap && isSpecRound(tk), flagSpecRoundCap)
		add(strings.Contains(tk.Body, reReviewHeading), flagReReview)
		add(strings.Contains(tk.Body, scopeChangedMark), flagScopeChanged)
		add(row.GrillingRounds >= manyRounds, flagManyRounds)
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
