package recovery

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/recovery"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const (
	investigateEntry    = "investigate"
	matchedEntryHeading = "Matched Entry"
	whatToBuildHeading  = "What to build"
)

// matchedEntryText describes the catalog entry for the investigate ticket's
// body and prompt; an unmatched failure says so.
func matchedEntryText(e recovery.Entry, matched bool) string {
	if !matched {
		return "No catalog entry matched this failure."
	}
	return fmt.Sprintf("%s (%s)", e.ID, e.Signature())
}

// InvestigatePrompt is what the agent is told on top of the skill command.
func InvestigatePrompt(t tickets.Ticket) string {
	if t.Type != string(schema.TypeInvestigate) {
		return ""
	}
	raw, err := os.ReadFile(t.Path)
	if err != nil {
		return ""
	}
	return "Matched catalog entry: " + strings.TrimSpace(schema.Section(schema.ParseBody(string(raw)), matchedEntryHeading))
}

// InvestigateRef is where an investigate ticket's detached worktree starts: the
// feature-branch tip, else the failed ticket's resolved base. ok is false when
// neither exists, so the caller falls back to the ordinary commitless ref.
func InvestigateRef(repo string, addr tickets.Address, t tickets.Ticket, epics []tickets.Epic) (ref string, ok bool) {
	if _, err := git.RevParse(repo, "refs/heads/"+addr.Epic); err == nil {
		return "refs/heads/" + addr.Epic, true
	}
	if t.Parent == nil {
		return "", false
	}
	for _, e := range epics {
		if e.Name != addr.Epic {
			continue
		}
		for _, p := range e.Tickets {
			if p.Identifier == *t.Parent {
				ref, _, _ = strings.Cut(p.ResolvedBase, "@")
				return ref, ref != ""
			}
		}
	}
	return "", false
}

// investigate forks a commitless investigate ticket off the failed ticket and
// queues it at the front. The parent stays paused; it waits on the child through
// the ordinary parent edge. It returns the child's address.
func (rec *Recovery) investigate(ref queue.TicketRef, f recovery.Failure, entry string) (string, error) {
	path, id, err := writeInvestigateTicket(ref, f, entry)
	if err != nil {
		return "", err
	}
	child := tickets.Address{Project: ref.Addr.Project, Epic: ref.Addr.Epic, ID: id}
	// queueAdd checks the index, so it must see the new ticket first.
	if err := rec.d.Index.Refresh(); err != nil {
		return "", fmt.Errorf("refresh after writing %s: %w", path, err)
	}
	res, err := queue.AddUnlessRemoved(rec.d.Queue, wire.QueueRequest{Address: child.String(), Front: true})
	if err != nil {
		return "", err
	}
	if res.Reason == wire.ReasonEpicRemoved {
		// A removal landed after the plan: the investigation waits for the epic's next queueing.
		if err := os.Remove(path); err != nil {
			return "", err
		}
		rec.recordDeferred(ref, f)
		return "", errEpicRemoved
	}
	if res.Refused {
		return "", fmt.Errorf("queue %s: %s", child, res.Message)
	}
	return child.String(), nil
}

// writeInvestigateTicket forks the investigation off the failed ticket, or, for
// an epic-level ref, adds it as a top-level ticket of the epic.
func writeInvestigateTicket(ref queue.TicketRef, f recovery.Failure, entry string) (path, id string, err error) {
	subject, who, done := ref.Addr.ID, "Ticket "+ref.Addr.ID, "the paused ticket recovered"
	var parent *schema.TicketID
	if ref.Addr.ID == "" {
		subject, who, done = "epic "+ref.Addr.Epic, "Epic "+ref.Addr.Epic, "the epic moving again"
	} else {
		p := schema.TicketID(ref.Addr.ID)
		parent = &p
	}
	return ticketwrite.WriteNewTicket(filepath.Join(ref.ProjectDir, ref.Addr.Epic), ref.Addr.ID, "investigate", func(id string) (schema.Ticket, string) {
		child := schema.Ticket{ID: schema.TicketID(id), Status: schema.StatusOpen, Type: schema.TypeInvestigate, Parent: parent}
		body := fmt.Sprintf(
			"\n# %s — Investigate %s\n\n## %s\n\n%s %s (%s): %s\n\nFind out why and fix it or report what a person must do. This ticket is commitless: put any code fix in a follow-up ticket (`gx tickets add --parent`) instead of committing here.\n\n## %s\n\n%s\n\n## Acceptance criteria\n\n- [ ] Cause found and %s, or the findings reported\n",
			id, subject, whatToBuildHeading, who, failurePhrases[f.Type], f.Kind, f.Reason, matchedEntryHeading, entry, done,
		)
		return child, body
	})
}
