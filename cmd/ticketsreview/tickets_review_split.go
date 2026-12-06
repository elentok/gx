package ticketsreview

import (
	"fmt"
	"strings"

	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/typedticket"
)

// rangeTrailerTickets is the ids of the epic's tickets that have a
// Ralph-Loop-Ticket trailer commit in the review range.
func rangeTrailerTickets(root, base, epic string) (map[string]bool, error) {
	commits, err := history.TrailerCommitsIn(root, base+"..HEAD", merge.TicketTrailerKey)
	if err != nil {
		return nil, err
	}
	ids := map[string]bool{}
	for _, c := range commits {
		for _, v := range c.Values {
			if e, id, ok := tickets.SplitTrailerValue(v); ok && e == epic {
				ids[id] = true
			}
		}
	}
	return ids, nil
}

// splitParentLines lists each split parent with no commit of its own and its
// direct code-changing children. A split parent is a code-changing ticket with
// a code-changing child. It has no commit of its own when it is commitless and
// no trailer commit in the range names it.
func splitParentLines(address string, e tickets.Epic, trailers map[string]bool) []string {
	code := typedticket.CodeChangingTickets(e)
	var lines []string
	for _, p := range code {
		if !p.Commitless || trailers[p.Identifier] {
			continue
		}
		var children []string
		for _, c := range code {
			if c.Parent != nil && *c.Parent == p.Identifier {
				children = append(children, fmt.Sprintf("%s/%s", address, c.Identifier))
			}
		}
		if len(children) > 0 {
			lines = append(lines, fmt.Sprintf("- %s/%s: %s", address, p.Identifier, strings.Join(children, ", ")))
		}
	}
	return lines
}
