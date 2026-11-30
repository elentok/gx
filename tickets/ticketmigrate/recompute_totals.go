package ticketmigrate

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// costTolerance is the cost difference read as equal: summing the same sessions
// in another order must not count as a change.
const costTolerance = 0.000001

// RecomputeInput is what RecomputeSessionTotals reads and writes.
type RecomputeInput struct {
	// Root is the tracker whose tickets are rewritten.
	Root string
	// Project is the project name in the conversations' ticket addresses; Root
	// may be a copy under another name.
	Project string
	// ConversationDir holds the conversation records; empty means none.
	ConversationDir string
	// DryRun reports conversation changes without saving them.
	DryRun bool
	// Totals and ConflictSessions are as in BackfillTicketTotals.
	Totals           func(ids []string) (tokens int64, cost float64, err error)
	ConflictSessions func(epicName, ticketID string) ([]string, error)
}

// RecomputeSessionTotals lowers the totals of the project's Claude
// conversations, then those of its tickets, to what their transcripts add up to
// now. It repairs totals summed over every assistant line instead of once per
// API response. A value never rises, and one with a missing source stays.
func RecomputeSessionTotals(in RecomputeInput) ([]tickets.MigrationChange, error) {
	var records []conversations.Record
	if in.ConversationDir != "" {
		var err error
		if records, err = conversations.List(in.ConversationDir); err != nil {
			return nil, err
		}
	}
	// Conversations come first: a ticket's sum includes theirs.
	changes, err := recomputeConversations(in, records)
	if err != nil {
		return changes, err
	}
	got, err := forEachEpic(in.Root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		return recomputeEpicTickets(in, records, epic)
	})
	return append(changes, got...), err
}

// recomputeConversations also lowers records in memory, so a dry run sums the
// tickets as the real run would.
func recomputeConversations(in RecomputeInput, records []conversations.Record) ([]tickets.MigrationChange, error) {
	var changes []tickets.MigrationChange
	for _, r := range records {
		if r.Harness != string(harness.Claude) || r.Totals == nil || !strings.HasPrefix(r.Ticket, in.Project+":") {
			continue
		}
		tokens, cost, err := in.Totals([]string{r.ID})
		if errors.Is(err, ErrUnreadable) {
			continue
		}
		if err != nil {
			return changes, fmt.Errorf("totals of conversation %s: %w", r.ID, err)
		}
		lowTokens, lowCost, lowered := lowerTotals(int64(r.Totals.TotalTokens), r.Totals.Cost, tokens, cost)
		if !lowered {
			continue
		}
		*r.Totals = conversations.Totals{TotalTokens: int(lowTokens), Cost: lowCost}
		if !in.DryRun {
			if err := conversations.SaveTotals(in.ConversationDir, r.ID, *r.Totals); err != nil {
				return changes, err
			}
		}
		changes = append(changes, tickets.MigrationChange{
			Path:  filepath.Join(in.ConversationDir, r.ID+".json"),
			Notes: []string{"conversation totals recomputed from transcript"},
		})
	}
	return changes, nil
}

func recomputeEpicTickets(in RecomputeInput, records []conversations.Record, epic *tickets.Epic) ([]tickets.MigrationChange, error) {
	var changes []tickets.MigrationChange
	for i := range epic.Tickets {
		t := &epic.Tickets[i]
		if t.TotalTokens == nil {
			continue
		}
		st, err := schema.ParseTicket(t.FilePath())
		if err != nil {
			return changes, err
		}
		ids := slices.Clone(st.SessionIDs)
		if len(ids) == 0 && st.Type == schema.TypeConflictResolution && st.Parent != nil {
			if ids, err = in.ConflictSessions(epic.Name, string(*st.Parent)); err != nil {
				return changes, fmt.Errorf("run log of %s: %w", epic.Name, err)
			}
		}
		addr := tickets.Address{Project: in.Project, Epic: epic.Name, ID: string(st.ID)}.String()
		chat, chats, complete := ticketConversations(records, addr)
		if !complete || (len(ids) == 0 && chats == 0) {
			continue
		}
		var tokens int64
		var cost float64
		if len(ids) > 0 {
			tokens, cost, err = in.Totals(ids)
			if errors.Is(err, ErrUnreadable) {
				continue
			}
			if err != nil {
				return changes, fmt.Errorf("totals of %s: %w", t.FilePath(), err)
			}
		}
		lowTokens, lowCost, lowered := lowerTotals(*t.TotalTokens, t.ActualCost,
			tokens+int64(chat.TotalTokens), cost+chat.Cost)
		if !lowered {
			continue
		}
		err = schema.UpdateTicketInner(t.FilePath(), func(st *schema.Ticket) {
			st.TotalTokens = &lowTokens
			st.ActualCost = lowCost
		})
		if err != nil {
			return changes, err
		}
		t.TotalTokens, t.ActualCost = &lowTokens, lowCost
		changes = append(changes, tickets.MigrationChange{
			Path:  t.FilePath(),
			Notes: []string{"tokens and cost recomputed from transcripts"},
		})
	}
	return changes, nil
}

// ticketConversations sums the records of addr and counts them. complete is
// false when one has no totals.
func ticketConversations(records []conversations.Record, addr string) (sum conversations.Totals, count int, complete bool) {
	for _, r := range records {
		if r.Ticket != addr {
			continue
		}
		if r.Totals == nil {
			return conversations.Totals{}, 0, false
		}
		count++
		sum.TotalTokens += r.Totals.TotalTokens
		sum.Cost += r.Totals.Cost
	}
	return sum, count, true
}

// lowerTotals takes the lower of the stored and recomputed value, field by
// field. lowered reports whether either one changed.
func lowerTotals(tokens int64, cost float64, newTokens int64, newCost float64) (int64, float64, bool) {
	lowered := false
	if newTokens < tokens {
		tokens, lowered = newTokens, true
	}
	if cost-newCost >= costTolerance {
		cost, lowered = newCost, true
	}
	return tokens, cost, lowered
}
