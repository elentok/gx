package tickets

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// maxFullBlockers is the most blockers whose sections are still printed in full.
const maxFullBlockers = 5

// printBlockers prints what each blocker of t left behind, so the implementer
// sees where the plan in t's body is out of date. It is generated at read time
// and never written to the ticket. A ref that does not resolve is reported in
// place: a bad blocker must not hide the ticket itself.
//
// With many blockers, or for a ticket that reads its epic's sections itself, the
// sections are mostly unread output, so only the commands to fetch them print.
func printBlockers(dirs config.Dirs, cwd string, a tickets.Address, t tickets.Ticket, w io.Writer) error {
	if len(t.BlockedBy) == 0 {
		return nil
	}
	if _, err := io.WriteString(w, "\nBlockers\n"); err != nil {
		return err
	}
	kind := schema.TicketType(t.Type)
	short := kind == schema.TypeVerify || kind == schema.TypeCodeReview || kind == schema.TypeMockReview || len(t.BlockedBy) > maxFullBlockers
	var resolved []tickets.Address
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
		resolved = append(resolved, blockerAddr)
		if short {
			continue
		}
		for _, heading := range blockerHeadings {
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
	if short {
		return printSectionHint(resolved, w)
	}
	return nil
}

var blockerHeadings = []string{schema.SpecDeviationsHeading, schema.IterationSummaryHeading}

// printSectionHint prints, per epic of the resolved blockers, the commands that
// print the sections the short block left out.
func printSectionHint(resolved []tickets.Address, w io.Writer) error {
	if len(resolved) == 0 {
		return nil
	}
	var epics []string
	ids := map[string][]string{}
	for _, a := range resolved {
		epic := a.Project + ":" + a.Epic
		if _, seen := ids[epic]; !seen {
			epics = append(epics, epic)
		}
		if !slices.Contains(ids[epic], a.ID) {
			ids[epic] = append(ids[epic], a.ID)
		}
	}
	if _, err := io.WriteString(w, "\nBlocker sections are left out. To read them:\n"); err != nil {
		return err
	}
	for _, epic := range epics {
		// One id that --tickets refuses would fail the whole command.
		filter := " --tickets " + strings.Join(ids[epic], ",")
		if slices.ContainsFunc(ids[epic], func(id string) bool {
			_, err := strconv.Atoi(id)
			return err != nil && !letteredIDRe.MatchString(id)
		}) {
			filter = ""
		}
		for _, heading := range blockerHeadings {
			if _, err := fmt.Fprintf(w, "gx tickets show %s --section %q%s\n", epic, heading, filter); err != nil {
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
