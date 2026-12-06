package recovery

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketmove"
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

// markReady turns the epic holding the ticket at path into a Ready epic.
func markReady(t *testing.T, path string) (epicPath string) {
	t.Helper()
	epicPath = filepath.Dir(filepath.Dir(path))
	if err := os.WriteFile(filepath.Join(epicPath, "ticket.md"), []byte("---\nstatus: open\nready_follow_ups: true\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return epicPath
}

// writeInBackground starts a repeat and gives it time to finish: one that has to
// wait for a lock is still running on return, and sends on the channel later.
func writeInBackground(t *testing.T, rec *Recovery) <-chan error {
	t.Helper()
	epicPath, err := rec.FollowUpsEpicPath("proj")
	if err != nil {
		t.Fatal(err)
	}
	done, ended := make(chan error, 1), make(chan struct{})
	go func() {
		_, err := WriteFollowUpIn(epicPath, "the web UI", repeatSpec)
		done <- err
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(200 * time.Millisecond):
	}
	return done
}

func TestWriteFollowUpIn_RepeatSurvivesARolledBackRemove(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "guard/a")
	promotedFollowUp(t, store, "06", "guard/b")
	ready := readyTicket(t, store, "05", "06")
	markReady(t, ready)
	forced := errors.New("forced")
	var done <-chan error

	err := readyepic.Remove(readyepic.RemoveRequest{
		Project: "proj", ProjectDir: filepath.Join(store, "proj"), Origins: []string{"proj:follow-ups/06"}, NoGit: true,
		Finish: func() error {
			done = writeInBackground(t, rec)
			return forced
		},
	})

	if !errors.Is(err, forced) {
		t.Fatalf("Remove = %v, want the forced error", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := part(t, ready, "05"); !strings.Contains(got, "Seen again in the web UI") {
		t.Errorf("the rollback lost the note:\n%s", ticketBody(t, ready))
	}
}

// The test takes the Ready epic's lock and deletes as readyepic.Remove does:
// Remove itself has already deleted by the time its Finish could start a note.
func TestWriteFollowUpIn_TicketGoneAfterTheWaitFilesANewDraft(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"ticket", "epic"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec, store := repeatFixture(t)
			promotedFollowUp(t, store, "05", "guard/a")
			ready := readyTicket(t, store, "05")
			epicPath := markReady(t, ready)
			gone := ready
			if name == "epic" {
				gone = epicPath
			}
			unlock, err := ticketmove.LockEpic(epicPath)
			if err != nil {
				t.Fatal(err)
			}

			done := writeInBackground(t, rec)
			err = os.RemoveAll(gone)
			unlock()

			if err != nil {
				t.Fatal(err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(gone); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("deleted %s came back: %v", name, err)
			}
			if n := len(followUpTickets(t, store)); n != 1 {
				t.Errorf("%d follow-ups, want a new draft", n)
			}
		})
	}
}

// An epic that is being deleted can lose its ticket.md before its tickets.
func TestWriteFollowUpIn_EpicWithoutTicketMDTakesNoRepeat(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "guard/a")
	ready := readyTicket(t, store, "05")
	if err := os.Remove(filepath.Join(filepath.Dir(filepath.Dir(ready)), "ticket.md")); err != nil {
		t.Fatal(err)
	}

	path := mustWriteIn(t, rec, "the web UI", repeatSpec)

	if path == ready || strings.Contains(ticketBody(t, ready), "Seen again") {
		t.Error("repeat went into a ticket of an epic with no ticket.md")
	}
	if n := len(followUpTickets(t, store)); n != 1 {
		t.Errorf("%d follow-ups, want a new draft", n)
	}
}

func TestWriteFollowUpIn_UnreadableTicketMD(t *testing.T) {
	t.Parallel()
	rec, store := repeatFixture(t)
	promotedFollowUp(t, store, "05", "guard/a")
	ready := readyTicket(t, store, "05")
	entry := filepath.Join(filepath.Dir(filepath.Dir(ready)), "ticket.md")
	// A directory fails to read with an error that is not not-exist, even as root.
	if err := os.Remove(entry); err != nil || os.Mkdir(entry, 0o755) != nil {
		t.Fatal(err)
	}
	epicPath, err := rec.FollowUpsEpicPath("proj")
	if err != nil {
		t.Fatal(err)
	}
	_, err = WriteFollowUpIn(epicPath, "the web UI", repeatSpec)
	if err == nil || strings.Contains(ticketBody(t, ready), "Seen again") || len(followUpTickets(t, store)) != 0 {
		t.Errorf("err = %v, want an error, no note in the unbuilt ticket and no draft", err)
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
