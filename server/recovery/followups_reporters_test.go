package recovery

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"

	"github.com/elentok/gx/server/ticketwrite"
	"github.com/elentok/gx/tickets"
)

// Each reporter of a follow-up reaches the unbuilt-ticket path through the one
// write function, so its own key must land in the part of the follow-up it made.

func TestFileFollowUp_PromotedProposalNotesTheRepeatInTheUnbuiltTicket(t *testing.T) {
	t.Parallel()
	rec, store, addr, path := mergedInvestigation(t, investigateReport(proposalCatalogEntry), "proj:follow-ups")
	promotedFollowUp(t, store, "05", dedupeKey(investigateReport(proposalCatalogEntry), proposalCatalogEntry))
	ready := readyTicket(t, store, "05")

	rec.FileFollowUp(addr, path)

	if want := "Seen again in " + addr.String(); !strings.Contains(part(t, ready, "05"), want) {
		t.Errorf("part lacks %q:\n%s", want, ticketBody(t, ready))
	}
	if n := len(followUpTickets(t, store)); n != 0 {
		t.Errorf("%d follow-ups filed, want none", n)
	}
}

func TestFileBrokenRule_PromotedRuleNotesTheRepeatInTheUnbuiltTicket(t *testing.T) {
	t.Parallel()
	rec, store := ruleFixture(t, "proj:follow-ups")
	report := brokenRule("box-needs-name", "v1")
	key := fmt.Sprintf("broken-rule/%s/%x", report.Rule, sha256.Sum256([]byte(report.Value)))
	promotedFollowUp(t, store, "05", key)
	ready := readyTicket(t, store, "05")

	fileRules(t, rec, report)

	if want := "Seen again in " + webUISource; !strings.Contains(part(t, ready, "05"), want) {
		t.Errorf("part lacks %q:\n%s", want, ticketBody(t, ready))
	}
	if n := len(followUpTickets(t, store)); n != 0 {
		t.Errorf("%d follow-ups filed, want none", n)
	}
}

// The long-ticket alert writes through Recovery.WriteFollowUp with this key; its
// own test uses a fake host, so this is the end of that path.
func TestWriteFollowUp_PromotedLongTicketKeyNotesTheRepeatInTheUnbuiltTicket(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "long-ticket")
	ready := readyTicket(t, store, "05")
	from := tickets.Address{Project: "proj", Epic: "epic-a", ID: "03"}

	if _, err := rec.WriteFollowUp(from, ticketwrite.FollowUp{Slug: "long-ticket", Title: "Long", Key: "long-ticket"}); err != nil {
		t.Fatal(err)
	}

	if want := "Seen again in proj:epic-a/03"; !strings.Contains(part(t, ready, "05"), want) {
		t.Errorf("part lacks %q:\n%s", want, ticketBody(t, ready))
	}
}
