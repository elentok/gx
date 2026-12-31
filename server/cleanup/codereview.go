package cleanup

import (
	"fmt"
	"io"
	"slices"

	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/typedticket"
)

// addCodeReview adds epic's code-review ticket, unless it has one.
func addCodeReview(c *Cleanup, project, epic string) (ops.CleanupWriteResult, error) {
	dir, err := tickets.ProjectDirByName(c.d.TicketStore, project)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	epics, err := tickets.Load(dir)
	if err != nil {
		return ops.CleanupWriteResult{}, err
	}
	// Matched against the loaded epics, so the name never becomes a path by itself.
	i := slices.IndexFunc(epics, func(e tickets.Epic) bool { return e.Name == epic })
	if i < 0 {
		return refuse(ops.ReasonCleanupUnknown, fmt.Sprintf("project %q has no epic %q", project, epic)), nil
	}
	path := epics[i].Path
	return ops.CleanupWriteResult{}, typedticket.Ensure(path, io.Discard, typedticket.CodeReview(path))
}

// canAddCodeReview reports whether an unmerged finished epic still lacks both
// ways to a review. A Design is left out: a review reads the commits named after
// its epic, and a Design's are named after its Slices.
func canAddCodeReview(e tickets.Epic) bool {
	return !e.IsMap && e.PRNumber == 0 && !slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool {
		return t.Type == string(schema.TypeCodeReview)
	})
}
