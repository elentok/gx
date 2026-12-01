package recovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

// promotedFollowUp archives a promoted follow-up carrying key, first filed at
// proj:follow-ups/id.
func promotedFollowUp(t *testing.T, store, id, key string) {
	t.Helper()
	body := "\n# " + id + " — Guard fired\n\n## Problem\n\nP.\n\n## Evidence\n\n" + dedupeLine(key) + "\n\n## Resolution\n\n- reason: promoted\n"
	writeTicketIn(t, filepath.Join(store, "proj", "follow-ups-archived"), id+"-guard.md",
		schema.Ticket{ID: schema.TicketID(id), Status: schema.StatusCancelled, Type: schema.TypeResearch, OriginalAddress: schema.OriginalAddresses{"proj:follow-ups/" + id}}, body)
}

func writeTicketIn(t *testing.T, epicPath, name string, tk schema.Ticket, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(epicPath, "ticket.md")); err != nil {
		if err := os.WriteFile(filepath.Join(epicPath, "ticket.md"), []byte("---\nstatus: open\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, err := schema.MarshalTicket(tk, body)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(epicPath, "issues", name)
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// readyTicket writes the unbuilt ticket "ready/01" made from the follow-ups at
// proj:follow-ups/<ids>, one "### From" block each in one Follow-ups section.
func readyTicket(t *testing.T, store string, ids ...string) string {
	t.Helper()
	var body string
	var origins schema.OriginalAddresses
	for i, id := range ids {
		addr := "proj:follow-ups/" + id
		origins = append(origins, addr)
		part := readyepic.Render("Fix "+id, "## What to build\n\nBuild it.\n", readyepic.FollowUp{Address: addr, Evidence: "evidence " + id})
		if i == 0 {
			body = part
			continue
		}
		_, block, _ := strings.Cut(part, "## Follow-ups\n\n")
		body += "\n" + block
	}
	return writeTicketIn(t, filepath.Join(store, "proj", "ready"), "01-fix.md",
		schema.Ticket{ID: "01", Status: schema.StatusOpen, Type: schema.TypeImplement, OriginalAddress: origins}, body)
}

// part is the Evidence of one follow-up's block in a ready ticket.
func part(t *testing.T, path, id string) string {
	t.Helper()
	body := ticketBody(t, path)
	_, rest, ok := strings.Cut(schema.Section(body, "Follow-ups"), "### From proj:follow-ups/"+id+"\n")
	if !ok {
		t.Fatalf("no part for %s:\n%s", id, body)
	}
	rest, _, _ = strings.Cut(rest, "### From ")
	_, ev, _ := strings.Cut(rest, "#### Evidence")
	return ev
}

func TestWriteFollowUpIn_PromotedKeyNotesTheRepeatInTheUnbuiltTicketsPart(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "guard/a")
	ready := readyTicket(t, store, "05")

	path := mustWriteIn(t, rec, "the web UI", repeatSpec)

	if path != ready {
		t.Fatalf("noted in %s, want %s", path, ready)
	}
	if want := "Seen again in the web UI on " + today() + "."; !strings.Contains(part(t, ready, "05"), want) {
		t.Errorf("Evidence part lacks %q:\n%s", want, ticketBody(t, ready))
	}
	if n := len(followUpTickets(t, store)); n != 0 {
		t.Errorf("%d follow-ups filed, want none", n)
	}
	mustWriteIn(t, rec, "the web UI", repeatSpec)
	if want := "Seen again in the web UI on " + today() + " (2 times)."; !strings.Contains(part(t, ready, "05"), want) {
		t.Errorf("second repeat not counted:\n%s", ticketBody(t, ready))
	}
}

func TestWriteFollowUpIn_BatchMemberGetsItsOwnPart(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "guard/a")
	promotedFollowUp(t, store, "06", "guard/b")
	ready := readyTicket(t, store, "05", "06")
	other := repeatSpec
	other.Key = "guard/b"

	mustWriteIn(t, rec, "the web UI", other)

	if got := part(t, ready, "06"); !strings.Contains(got, "Seen again in the web UI") {
		t.Errorf("second member's part lacks the note:\n%s", ticketBody(t, ready))
	}
	if got := part(t, ready, "05"); strings.Contains(got, "Seen again") {
		t.Errorf("first member's part took the note:\n%s", ticketBody(t, ready))
	}
}

func TestWriteFollowUpIn_BuiltOrCancelledTicketTakesNoRepeat(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"merged", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec, store := repeatFixture(t)
			promotedFollowUp(t, store, "05", "guard/a")
			ready := readyTicket(t, store, "05")
			switch name {
			case "merged":
				stamp := "---\nstatus: open\nmerged_at: 2026-01-02T03:04:05Z\n---\n"
				if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(ready)), "ticket.md"), []byte(stamp), 0o644); err != nil {
					t.Fatal(err)
				}
			case "cancelled":
				if err := schema.UpdateTicket(ready, func(tk *schema.Ticket) { tk.Status = schema.StatusCancelled }); err != nil {
					t.Fatal(err)
				}
			}

			path := mustWriteIn(t, rec, "the web UI", repeatSpec)

			if path == ready || strings.Contains(ticketBody(t, ready), "Seen again") {
				t.Errorf("repeat went into the %s ticket", name)
			}
			if n := len(followUpTickets(t, store)); n != 1 {
				t.Errorf("%d follow-ups, want a new one", n)
			}
		})
	}
}

func TestWriteFollowUpIn_OpenDraftBeatsTheUnbuiltTicket(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "guard/a")
	ready := readyTicket(t, store, "05")
	draft := writeTicketIn(t, filepath.Join(store, "proj", "follow-ups"), "07-guard.md",
		schema.Ticket{ID: "07", Status: schema.StatusDraft, Type: schema.TypeResearch},
		"\n# 07 — Guard fired\n\n## Evidence\n\n"+dedupeLine("guard/a")+"\n")

	path := mustWriteIn(t, rec, "the web UI", repeatSpec)

	if path != draft || strings.Contains(ticketBody(t, ready), "Seen again") {
		t.Errorf("noted in %s, want the draft %s and nothing in the unbuilt ticket", path, draft)
	}
}

func TestFileBadRoundBlocks_PromotedKeyNotesTheRoundInTheUnbuiltTicket(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", badBlockKey)
	ready := readyTicket(t, store, "05")

	rec.FileBadRoundBlocks("s1", chat.DesignRef{Ticket: "proj:map/01"}, "❓ **Q1** Which store?\n\n```gx-question\noptions: [unclosed\n```\n")

	if got := part(t, ready, "05"); !strings.Contains(got, "Seen again: ") || !strings.Contains(got, "Round: ") {
		t.Errorf("part lacks the round:\n%s", ticketBody(t, ready))
	}
	if n := len(followUpTickets(t, store)); n != 0 {
		t.Errorf("%d follow-ups filed, want none", n)
	}
}
