// Package typedticket adds the tickets gx writes to an epic on its own, for the
// CLI and the server alike: the one ticket of a type an epic keeps (code review,
// verify), and the ones it has several of (mock review fixes and their verifies).
package typedticket

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/tickets/ticketmove"
)

// Spec is what differs between the tickets gx writes. Name doubles as the
// filename suffix and the label in messages.
type Spec struct {
	Type      schema.TicketType
	Name      string
	Body      func(id, epicName string) string
	BlockedBy []schema.TicketID

	// ContextWindow sizes the new ticket from the epic it joins.
	ContextWindow func(tickets.Epic) int
}

// Ensure is a no-op when epicPath already has a ticket of spec.Type, else it
// stamps out an open stub. The epic lock is held across the check and the write
// so two callers can't both add one.
func Ensure(epicPath string, w io.Writer, spec Spec) error {
	epicPath = filepath.Clean(epicPath)

	epic, unlock, err := ticketmove.LoadLockedEpic(epicPath)
	if err != nil {
		return err
	}
	defer unlock()
	return EnsureLocked(*epic, epicPath, w, spec)
}

// EnsureLocked is Ensure for a caller that holds the epic's lock and has loaded it.
func EnsureLocked(epic tickets.Epic, epicPath string, w io.Writer, spec Spec) error {
	for _, t := range epic.Tickets {
		if t.Type == string(spec.Type) {
			fmt.Fprintf(w, "%s: already has a %s ticket (%s)\n", epicPath, spec.Name, t.DisplayNumber())
			return nil
		}
	}
	_, err := AddLocked(epic, epicPath, w, spec)
	return err
}

// AddLocked is EnsureLocked without the one-per-type check, so it also serves
// tickets an epic has several of. It returns the new ticket's id, also with the
// error of a written ticket that failed validation, so the caller can remove it.
func AddLocked(epic tickets.Epic, epicPath string, w io.Writer, spec Spec) (string, error) {
	id, err := ticketmove.NextTicketID(epic, "")
	if err != nil {
		return "", err
	}
	stubPath := filepath.Join(epicPath, "issues", fmt.Sprintf("%s-%s.md", id, spec.Name))

	stub := schema.Ticket{
		ID:                    schema.TicketID(id),
		Status:                schema.StatusOpen,
		Type:                  spec.Type,
		ExpectedContextWindow: spec.ContextWindow(epic),
		BlockedBy:             spec.BlockedBy,
	}
	address, ok := tickets.AddressOfPath(stubPath, id)
	if !ok {
		return "", fmt.Errorf("no address for new ticket %s", stubPath)
	}
	stub.StampCreated(time.Now().UTC(), address.String())

	out, err := schema.MarshalTicket(stub, spec.Body(id, epic.Name))
	if err != nil {
		return "", fmt.Errorf("marshaling stub ticket: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(stubPath), 0755); err != nil {
		return "", err
	}
	if err := fsutil.WriteFileAtomic(stubPath, out); err != nil {
		return "", fmt.Errorf("writing stub ticket %s: %w", stubPath, err)
	}

	if _, err := schema.ParseTicket(stubPath); err != nil {
		return id, fmt.Errorf("stub ticket %s failed validation: %w", stubPath, err)
	}

	fmt.Fprintf(w, "%s: created %s stub\n", stubPath, spec.Name)
	return id, nil
}

// A review's context grows with the number of tickets it checks. Code-review
// tickets are exempt from the split limit, so the cap may pass it.
const (
	codeReviewBaseWindow      = 30000
	codeReviewPerTicketWindow = 2000
	codeReviewMaxWindow       = 80000
)

// CodeReviewContextWindow is the expected window of an epic's code review.
func CodeReviewContextWindow(e tickets.Epic) int {
	return min(codeReviewBaseWindow+codeReviewPerTicketWindow*len(CodeChangingTickets(e)), codeReviewMaxWindow)
}

// CodeChangingTickets lists, in ticket order, the epic's tickets that change
// code: implement tickets, fix children included, that were not cancelled.
func CodeChangingTickets(e tickets.Epic) []tickets.Ticket {
	var out []tickets.Ticket
	for _, tk := range e.Tickets {
		if tk.Type == string(schema.TypeImplement) && !tk.IsCancelled() {
			out = append(out, tk)
		}
	}
	slices.SortStableFunc(out, func(a, b tickets.Ticket) int {
		return cmp.Or(cmp.Compare(a.Number, b.Number), cmp.Compare(a.Identifier, b.Identifier))
	})
	return out
}

// CodeReview is the spec of an epic's code review ticket.
func CodeReview(epicPath string) Spec {
	specLine := SpecLine(epicPath)
	return Spec{
		Type:          schema.TypeCodeReview,
		Name:          "code-review",
		ContextWindow: CodeReviewContextWindow,
		Body: func(id, epicName string) string {
			return fmt.Sprintf("\n# %s — Code review: %s\n\n## What to review\n\n%sThe epic's commits: those whose subject starts with `%[2]s/`.\n\n## Test seams\n\nnone — review ticket, opens fix tickets as children (`gx tickets add <epic> --parent <this-id> --slug <slug> ...` writes `parent:` pointing back here) if it finds anything.\n\n## Acceptance criteria\n\n- [ ] Full epic reviewed for correctness and cross-ticket consistency\n- [ ] Any findings opened as child fix tickets\n", id, epicName, specLine)
		},
	}
}

const mockReviewContextWindow = 60000

// MockReview is the spec of an epic's mock review ticket.
func MockReview() Spec {
	return Spec{
		Type:          schema.TypeMockReview,
		Name:          "mock-review",
		ContextWindow: func(tickets.Epic) int { return mockReviewContextWindow },
		Body: func(id, epicName string) string {
			return fmt.Sprintf("\n# %s — Mock review: %s\n\n## What to review\n\ngx runs the check of every state of every mock the epic's tickets list. gx adds this ticket itself: no planner writes it.\n\n## Test seams\n\nnone — review ticket.\n\n## Acceptance criteria\n\n- [ ] Every listed mock state is checked\n", id, epicName)
		},
	}
}

// SpecLine names the epic's spec, or is empty when there is none.
func SpecLine(epicPath string) string {
	if spec := ticketgit.EpicSpecPath(filepath.Clean(epicPath)); spec != "" {
		return "Spec: `" + spec + "`\n\n"
	}
	return ""
}
