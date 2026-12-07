package ticketspec

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/tickets/schema"
)

// SplitLimitFiles is the most estimated code files one review takes. A Design
// plan above it needs a split or a written reason.
const SplitLimitFiles = 50

// PlanSize is the estimated size of the code a plan changes.
type PlanSize struct {
	Tickets, Files, Lines int
}

// EstimatePlanSize counts the implement tickets only. Each is 2.3 code files
// (rounded up over the plan) and 260 changed lines.
func EstimatePlanSize(tickets []DraftTicket) PlanSize {
	n := 0
	for _, t := range tickets {
		if t.Type == string(schema.TypeImplement) {
			n++
		}
	}
	return PlanSize{Tickets: n, Files: (n*23 + 9) / 10, Lines: n * 260}
}

func (s PlanSize) String() string {
	return fmt.Sprintf("%d implement tickets, %d code files, %d changed lines", s.Tickets, s.Files, s.Lines)
}

// CheckSplit refuses a plan above the limit that gives no reason to stay whole.
func (p DraftPlan) CheckSplit() error {
	size := EstimatePlanSize(p.Tickets)
	if size.Files <= SplitLimitFiles || strings.TrimSpace(p.NoSplitReason) != "" {
		return nil
	}
	return fmt.Errorf("the plan is too big for one review: %s, over the limit of %d code files: split the plan into Slices, or give no_split_reason", size, SplitLimitFiles)
}
