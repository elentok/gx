package ticketmigrate

import (
	"fmt"
	"path/filepath"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/epicstats"
)

// RecomputeEpicInput is what RecomputeEpicTotals reads and writes. The fields
// are as in RecomputeInput.
type RecomputeEpicInput struct {
	Root            string
	Project         string
	ConversationDir string
}

// RecomputeEpicTotals lowers total_tokens and actual_cost on the project's loop
// epics to the sum of their tickets, and on its maps to the sum of their
// conversations. It runs after RecomputeSessionTotals, which lowers both
// sources. A value never rises, and one whose sum is incomplete stays.
func RecomputeEpicTotals(in RecomputeEpicInput) ([]tickets.MigrationChange, error) {
	return forEachEpic(in.Root, func(epic *tickets.Epic) ([]tickets.MigrationChange, error) {
		if epic.TotalTokens == nil || epic.IsPlanEpic() {
			return nil, nil
		}
		tokens, cost, ok, err := epicSum(in, *epic)
		if err != nil || !ok {
			return nil, err
		}
		lowTokens, lowCost, lowered := lowerTotals(*epic.TotalTokens, epic.ActualCost, tokens, cost)
		if !lowered {
			return nil, nil
		}
		// Only a lowered key is written, so an absent actual_cost is not added.
		fields := map[string]any{}
		if lowTokens != *epic.TotalTokens {
			fields["total_tokens"] = lowTokens
		}
		if lowCost != epic.ActualCost {
			fields["actual_cost"] = lowCost
		}
		if err := epicstamp.OverwriteEpicFieldsInner(epic.Path, fields); err != nil {
			return nil, err
		}
		return []tickets.MigrationChange{{
			Path:  filepath.Join(epic.Path, "ticket.md"),
			Notes: []string{"epic tokens and cost recomputed"},
		}}, nil
	})
}

// epicSum is what epic's totals add up to now; ok false means the sum is
// incomplete. A map's rule is the one that stamped it at completion.
func epicSum(in RecomputeEpicInput, epic tickets.Epic) (tokens int64, cost float64, ok bool, err error) {
	if !epic.IsMap {
		stats := epicstats.Sum(epic.Tickets)
		if stats.TotalTokens == nil {
			return 0, 0, false, nil
		}
		return *stats.TotalTokens, stats.ActualCost, true, nil
	}
	if in.ConversationDir == "" {
		return 0, 0, false, nil
	}
	label := in.Project + ":" + epic.Name
	sum, ok, err := conversations.SumEpicTotals(in.ConversationDir, label, epic.CreatedAt)
	if err != nil {
		return 0, 0, false, fmt.Errorf("conversation totals of %s: %w", label, err)
	}
	return int64(sum.TotalTokens), sum.Cost, ok, nil
}
