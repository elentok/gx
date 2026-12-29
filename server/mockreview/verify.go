package mockreview

import (
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/tickets"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/typedticket"
)

// A one-fix verify reads far less than an epic's verify.
const fixVerifyContextWindow = 30000

// addFixVerifies adds the verify ticket of each fix that reported changed
// behaviour. It reads the report, not the done status: the ticket must exist
// before the fix is done, or the review could start first. It reads no file for
// an epic with no review still to finish.
func addFixVerifies(log *slog.Logger, e tickets.Epic) {
	open := slices.ContainsFunc(e.Tickets, func(t tickets.Ticket) bool { return t.IsMockReview() && !t.IsTerminal() })
	if !open || filepath.Base(filepath.Dir(e.Path)) == filepath.Base(tickets.ArchiveDir("")) {
		return
	}
	data, err := reviewdata.Load(e.Path)
	if err != nil {
		log.Warn("read mock review", "epic", e.Path, "err", err)
		return
	}
	for _, id := range owedVerifies(e, data) {
		if err := addFixVerify(e.Path, id); err != nil {
			log.Warn("add verify of fix", "epic", e.Path, "ticket", id, "err", err)
		}
	}
}

// owedVerifies are the fix tickets that changed behaviour and have no verify.
func owedVerifies(e tickets.Epic, data reviewdata.Data) []string {
	var ids []string
	for _, t := range e.Tickets {
		id := t.Identifier
		if !slices.Contains(data.FixTickets, id) || data.FixVerifies[id] != "" {
			continue
		}
		if parsed, err := schema.ParseTicket(t.Path); err == nil && parsed.BehaviourChanged == "yes" {
			ids = append(ids, id)
		}
	}
	return ids
}

func addFixVerify(epicPath, fix string) error {
	// Update holds the epic's lock, so two rescans cannot both add one.
	return reviewdata.Update(epicPath, func(d *reviewdata.Data) error {
		if d.FixVerifies[fix] != "" {
			return nil
		}
		id, err := typedticket.AddLocked(tickets.LoadEpicAt(epicPath), epicPath, io.Discard, fixVerify(fix))
		if err != nil {
			return err
		}
		if d.FixVerifies == nil {
			d.FixVerifies = map[string]string{}
		}
		d.FixVerifies[fix] = id
		return nil
	})
}

func fixVerify(fix string) typedticket.Spec {
	return typedticket.Spec{
		Type:          schema.TypeVerify,
		Name:          "verify-fix",
		ContextWindow: func(tickets.Epic) int { return fixVerifyContextWindow },
		BlockedBy:     []schema.TicketID{schema.TicketID(fix)},
		Body: func(id, epicName string) string {
			return fmt.Sprintf("\n# %[1]s — Verify fix %[3]s: %[2]s\n\n## What to build\n\nTicket %[3]s fixed the build after the mock review and reported that the fix changes behaviour.\n\nDo not read the spec: the expected behaviour is in ticket %[3]s. Only when that is unclear, read only the spec lines about the changed behaviour. Judge the fix only, not the other stories of the Slice.\n\n1. Check the changed behaviour in a running gx.\n2. Review that fix's commits only: those whose subject starts with `%[2]s/%[3]s:`. Make no code review ticket.\n3. Run `gx check --auto`.\n\n## Test seams\n\nnone — verify ticket.\n\n## Acceptance criteria\n\n- [ ] The changed behaviour of ticket %[3]s works in a running gx\n- [ ] The commits of ticket %[3]s are reviewed\n- [ ] Any finding opened as a child ticket\n", id, epicName, fix)
		},
	}
}
