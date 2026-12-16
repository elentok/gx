package ticketsdraft

import (
	"fmt"
	"io"
	"time"

	"github.com/elentok/gx/cmd/claimlint"
	"github.com/elentok/gx/tickets/ticketspec"
)

// recordDraft rewrites the progress file with one row per ticket of the plan,
// and checks every handed-in body again. It reports whether one is refused.
// The caller holds the progress lock.
func (d Deps) recordDraft(o draftOptions, plan []ticketspec.DraftTicket, w io.Writer) (refused bool, err error) {
	old, err := ticketspec.ReadProgress(o.ManifestPath)
	if err != nil {
		return false, err
	}
	next := ticketspec.Progress{StartedAt: old.StartedAt, Refusals: old.Refusals, ConfirmedSplit: old.ConfirmedSplit}
	if next.StartedAt.IsZero() {
		next.StartedAt, next.Refusals = time.Now().UTC(), new(int)
	}
	var checker *ticketspec.BodyChecker
	// One for the whole re-check, so it builds the checkout once.
	var commands *claimlint.Commands
	for _, t := range plan {
		row := ticketspec.TicketProgress{Slug: t.Slug, State: ticketspec.ProgressWaiting}
		if r := old.Ticket(t.Slug); r != nil {
			row = *r
		}
		row.Title = t.Title
		row.Plan(t.Writer)
		if row.State != ticketspec.ProgressWaiting {
			if checker == nil {
				commands = d.commandChecker(o.Cwd)
				defer commands.Close()
				c, err := d.bodyChecker(o.Cwd, o.EpicArg, o.ManifestPath, commands)
				if err != nil {
					return false, err
				}
				checker = &c
			}
			file, err := ticketspec.LoadWriterFile(o.ManifestPath, row.Slug)
			if err != nil {
				return false, err
			}
			if _, err := handIn(*checker, o.ManifestPath, &row, file.Dropped(len(t.MockStates) > 0)); err != nil {
				return false, err
			}
		}
		if row.State == ticketspec.ProgressRefused {
			refused = true
			printRefused(w, row)
		}
		next.Tickets = append(next.Tickets, row)
	}
	if commands != nil && commands.JudgedBy() != "" {
		fmt.Fprintln(w, commands.JudgedBy())
	}
	return refused, ticketspec.WriteProgress(o.ManifestPath, next)
}
