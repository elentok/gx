package tickets

import (
	"fmt"
	"io"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// printBlockers prints what each blocker of t left behind, so the implementer
// sees where the plan in t's body is out of date. It is generated at read time
// and never written to the ticket. A ref that does not resolve is reported in
// place: a bad blocker must not hide the ticket itself.
func printBlockers(dirs config.Dirs, cwd string, a tickets.Address, t tickets.Ticket, w io.Writer) error {
	if len(t.BlockedBy) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "\nBlockers\n"); err != nil {
		return err
	}
	for _, ref := range t.BlockedBy {
		blockerAddr, blocker, err := findBlocker(dirs, cwd, a, ref)
		if err != nil {
			if _, err := fmt.Fprintf(w, "%s: cannot resolve: %v\n", ref, err); err != nil {
				return err
			}
			continue
		}
		if _, err := fmt.Fprintf(w, "%s  %s  %s\n", blockerAddr, blocker.Title, blocker.Status); err != nil {
			return err
		}
		for _, heading := range []string{schema.SpecDeviationsHeading, schema.IterationSummaryHeading} {
			content := schema.Section(blocker.Body, heading)
			if heading == schema.IterationSummaryHeading {
				content = schema.WithoutEmptyGxEntries(content)
			}
			if content == "" {
				continue
			}
			if _, err := fmt.Fprintf(w, "## %s: %s\n\n%s\n\n", blockerAddr, heading, content); err != nil {
				return err
			}
		}
	}
	return nil
}

// findBlocker resolves ref relative to the blocked ticket's own epic, not to
// the epic of the worktree the command runs in.
func findBlocker(dirs config.Dirs, cwd string, blocked tickets.Address, ref string) (tickets.Address, tickets.Ticket, error) {
	a, err := tickets.ParseAddress(ref, tickets.AddressContext{Project: blocked.Project, Epic: blocked.Epic})
	if err != nil {
		return a, tickets.Ticket{}, err
	}
	a, t, err := ticketref.FindTicket(dirs, cwd, a.String())
	if err == nil && t.ReadErr != "" {
		err = fmt.Errorf("%s: %s", a, t.ReadErr)
	}
	return a, t, err
}
