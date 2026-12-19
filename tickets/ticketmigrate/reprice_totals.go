package ticketmigrate

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
)

// RepriceTotals recomputes the saved costs of the project's Claude
// conversations, and of its unfiled ones, then those of its tickets, epics and
// maps. Unlike RecomputeSessionTotals a cost may rise, and no token figure
// changes. A value stays when a source is missing or has fewer tokens than the
// value counts.
func RepriceTotals(in RecomputeInput) ([]tickets.MigrationChange, error) {
	var records []conversations.Record
	if in.ConversationDir != "" {
		var err error
		if records, err = conversations.List(in.ConversationDir); err != nil {
			return nil, err
		}
		records = slices.DeleteFunc(records, conversations.Record.IsSession)
	}
	// Conversations come first: a ticket's sum includes theirs.
	changes, deltas, err := repriceConversations(in, records)
	if err != nil {
		return changes, err
	}
	claims, err := collectClaims(in, records)
	if err != nil {
		return changes, err
	}
	got, err := forEachEpic(in.Root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		changes, err := repriceEpicTickets(in, records, claims, epic)
		if err != nil {
			return changes, err
		}
		got, err := repriceEpic(in, deltas, *epic)
		return append(changes, got...), err
	})
	return append(changes, got...), err
}

// priced reports whether r's cost comes from its transcript. A record that
// counts no tokens, such as one from the grilling backfill, must keep adding
// nothing to the sums.
func priced(r conversations.Record) bool {
	return r.Harness == string(harness.Claude) && r.Totals.TotalTokens > 0
}

// repriceConversations also reprices records in memory, so a dry run sums the
// tickets as the real run would. deltas is the cost change by ticket address.
func repriceConversations(in RecomputeInput, records []conversations.Record) (changes []tickets.MigrationChange, deltas map[string]float64, err error) {
	deltas = map[string]float64{}
	for _, r := range records {
		own := r.Ticket == "" || strings.HasPrefix(r.Ticket, in.Project+":")
		if r.Totals == nil || !priced(r) || !own {
			continue
		}
		cost, ok, err := coveringCost(in, []string{r.ID}, int64(r.Totals.TotalTokens))
		if err != nil {
			return changes, deltas, fmt.Errorf("totals of conversation %s: %w", r.ID, err)
		}
		if !ok || sameCost(cost, r.Totals.Cost) {
			continue
		}
		deltas[r.Ticket] += cost - r.Totals.Cost
		r.Totals.Cost = cost
		if !in.DryRun {
			if err := conversations.SaveTotals(in.ConversationDir, r.ID, *r.Totals); err != nil {
				return changes, deltas, err
			}
		}
		changes = append(changes, tickets.MigrationChange{
			Path:  filepath.Join(in.ConversationDir, r.ID+".json"),
			Notes: []string{"conversation cost repriced from transcript"},
		})
	}
	return changes, deltas, nil
}

// repriceEpicTickets also reprices epic's tickets in memory, for the epic's sum.
func repriceEpicTickets(in RecomputeInput, records []conversations.Record, claims addressClaims, epic *tickets.Epic) ([]tickets.MigrationChange, error) {
	var changes []tickets.MigrationChange
	for i := range epic.Tickets {
		t := &epic.Tickets[i]
		if t.TotalTokens == nil {
			continue
		}
		cost, ok, err := ticketCost(in, records, claims, epic.Name, *t)
		if err != nil {
			return changes, err
		}
		if !ok || sameCost(cost, t.ActualCost) {
			continue
		}
		t.ActualCost = cost
		if !in.DryRun {
			err = schema.UpdateTicketInner(t.FilePath(), func(st *schema.Ticket) { st.ActualCost = cost })
			if err != nil {
				return changes, err
			}
		}
		changes = append(changes, tickets.MigrationChange{
			Path:  t.FilePath(),
			Notes: []string{"cost repriced from transcripts"},
		})
	}
	return changes, nil
}

// ticketCost is what t costs now; ok false means its sources are incomplete.
func ticketCost(in RecomputeInput, records []conversations.Record, claims addressClaims, epicName string, t tickets.Ticket) (cost float64, ok bool, err error) {
	ids, addrs, ok, err := ticketSources(in, records, claims, epicName, t)
	if err != nil || !ok {
		return 0, false, err
	}
	chat, chats, complete := ticketConversations(records, addrs)
	if !complete || (len(ids) == 0 && chats == 0) {
		return 0, false, nil
	}
	// A priced record counts at its transcript's cost, so one that is missing or
	// short keeps the ticket. The others count as stored.
	for _, r := range records {
		if !slices.Contains(addrs, r.Ticket) {
			continue
		}
		got := r.Totals.Cost
		if priced(r) {
			got, ok, err = coveringCost(in, []string{r.ID}, int64(r.Totals.TotalTokens))
			if err != nil {
				return 0, false, fmt.Errorf("totals of conversation %s: %w", r.ID, err)
			}
			if !ok {
				return 0, false, nil
			}
		}
		cost += got
	}
	sessionTokens := *t.TotalTokens - int64(chat.TotalTokens)
	if len(ids) == 0 {
		return cost, sessionTokens <= 0, nil
	}
	got, ok, err := coveringCost(in, ids, sessionTokens)
	if err != nil {
		return 0, false, fmt.Errorf("totals of %s: %w", t.FilePath(), err)
	}
	return cost + got, ok, nil
}

// repriceEpic writes the epic's cost as the sum of its tickets, or of its
// conversations for a map.
func repriceEpic(in RecomputeInput, deltas map[string]float64, epic tickets.Epic) ([]tickets.MigrationChange, error) {
	if epic.TotalTokens == nil || epic.IsPlanEpic() {
		return nil, nil
	}
	tokens, cost, ok, err := epicSum(RecomputeEpicInput{
		Root: in.Root, Project: in.Project, ConversationDir: in.ConversationDir,
	}, epic)
	if err != nil || !ok || tokens < *epic.TotalTokens {
		return nil, err
	}
	// A map's sum is read from disk, which a dry run leaves unpriced.
	if in.DryRun && epic.IsMap {
		label := in.Project + ":" + epic.Name
		for addr, delta := range deltas {
			if addr == label || strings.HasPrefix(addr, label+"/") {
				cost += delta
			}
		}
	}
	if sameCost(cost, epic.ActualCost) {
		return nil, nil
	}
	if !in.DryRun {
		if err := epicstamp.OverwriteEpicFieldsInner(epic.Path, map[string]any{"actual_cost": cost}); err != nil {
			return nil, err
		}
	}
	return []tickets.MigrationChange{{
		Path:  filepath.Join(epic.Path, "ticket.md"),
		Notes: []string{"epic cost repriced"},
	}}, nil
}

// coveringCost is the cost of ids; ok false means a transcript is unreadable, or
// they add up to fewer than tokens.
func coveringCost(in RecomputeInput, ids []string, tokens int64) (cost float64, ok bool, err error) {
	got, cost, err := in.Totals(ids)
	if errors.Is(err, ErrUnreadable) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return cost, got >= tokens, nil
}

func sameCost(a, b float64) bool {
	return math.Abs(a-b) < costTolerance
}
