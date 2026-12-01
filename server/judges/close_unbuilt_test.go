package judges_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

func TestSubmit_ADuplicateOfAMemberNotesOnlyThatMembersPart(t *testing.T) {
	r, _ := judging(t, func(store string) {
		seedLists(t)(store)
		for _, id := range []string{"02", "03"} {
			write(t, store, "follow-ups-archived", id, "member", servertest.TicketOpts{Status: "cancelled", OriginalAddress: "proj:follow-ups/" + id})
			appendFile(t, ticketPath(store, "follow-ups-archived", id, "member"), "\n## Resolution\n\n- reason: promoted\n")
		}
		body := readyepic.Render("Fix 02", "## What to build\n\nBuild it.\n", readyepic.FollowUp{Address: "proj:follow-ups/02", Evidence: "evidence 02"})
		second := readyepic.Render("Fix 03", "## What to build\n\nBuild it.\n", readyepic.FollowUp{Address: "proj:follow-ups/03", Evidence: "evidence 03"})
		_, block, _ := strings.Cut(second, "## Follow-ups\n\n")
		body += "\n" + block
		err := schema.UpdateTicketWithBody(ticketPath(store, "work", "01", "batch-ticket"), func(_ *schema.Ticket, b *string) { *b = body })
		if err != nil {
			t.Fatal(err)
		}
	})
	res := duplicateOf("proj:follow-ups-archived/03")
	res.Evidence = "adds b.go"

	if got := r.submit(t, judge, judged, res); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}

	path := ticketPath(r.h.TicketStore, "work", "01", "batch-ticket")
	text := read(t, path)
	follow := schema.Section(schema.ParseBody(text), "Follow-ups")
	first, second, _ := strings.Cut(follow, "### From proj:follow-ups/03")
	if !strings.Contains(second, "evidence 03\n\n- Seen again in "+judged.String()) {
		t.Errorf("part of 03 lacks the note:\n%s", follow)
	}
	if strings.Contains(first, "Seen again") || strings.Contains(schema.Section(schema.ParseBody(text), "Evidence"), "Seen again") {
		t.Errorf("the note leaked outside 03's part:\n%s", text)
	}
	if _, err := schema.ParseTicket(path); err != nil {
		t.Errorf("ticket no longer parses: %v", err)
	}
	if err := tickets.ValidateProject(filepath.Join(r.h.TicketStore, "proj")); err != nil {
		t.Errorf("project no longer validates: %v", err)
	}
}
