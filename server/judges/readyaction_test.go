package judges_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/readyepic"
	"github.com/elentok/gx/tickets/schema"
)

// promoted is a server whose judged follow-up was promoted into the open Ready
// epic; it returns the archived follow-up's address and file.
func promoted(t *testing.T, seed func(store string)) (r rig, address, path string) {
	t.Helper()
	r, _ = judging(t, seed)
	if got := r.submit(t, judge, judged, readyResult()); got.Refused {
		t.Fatalf("refused: %s", got.Message)
	}
	paths := archivedPaths(t, r.h.TicketStore)
	if len(paths) != 1 {
		t.Fatalf("archived = %q, want the promoted follow-up", paths)
	}
	id, _, _ := strings.Cut(filepath.Base(paths[0]), "-")
	return r, "proj:" + tickets.ArchivedFollowUpsEpic + "/" + id, paths[0]
}

func readyCall(t *testing.T, call func(ctx context.Context) (string, bool, string)) (string, bool, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return call(ctx)
}

func readyClose(t *testing.T, r rig, address, reason, kept, note string) (closed string, refused bool, message string) {
	t.Helper()
	return readyCall(t, func(ctx context.Context) (string, bool, string) {
		res, err := r.h.Client.Judges.ReadyCloseFollowUp(ctx, address, reason, kept, note)
		if err != nil {
			t.Fatal(err)
		}
		return res.Closed, res.Refused, res.Message
	})
}

func readyMove(t *testing.T, r rig, address, backlog, note string) (moved string, refused bool, message string) {
	t.Helper()
	return readyCall(t, func(ctx context.Context) (string, bool, string) {
		res, err := r.h.Client.Judges.ReadyMoveFollowUp(ctx, address, backlog, note)
		if err != nil {
			t.Fatal(err)
		}
		return res.Moved, res.Refused, res.Message
	})
}

// seedLater is a Backlog with one open ticket.
func seedLater(t *testing.T) func(store string) {
	return func(store string) {
		write(t, store, "later", "01", "backlog-ticket", servertest.TicketOpts{})
		backlog(t, store, "later")
	}
}

func readyEpicDir(r rig) string { return filepath.Join(r.h.TicketStore, "proj", "ready-follow-ups") }

func TestReadyClose_EachReasonRewritesTheResolutionAndLeavesTheEpic(t *testing.T) {
	t.Parallel()
	const kept = "proj:later/01"
	for _, c := range []struct{ reason, kept, note, want string }{
		{"not-worth-it", "", "too small", "- reason: not-worth-it\n- note: too small\n"},
		{"fixed", "", "", "- reason: fixed\n"},
		{"obsolete", "", "gone", "- reason: obsolete\n- note: gone\n"},
		{"duplicate", kept, "same cause", "- reason: duplicate\n- note: " + kept + " same cause\n"},
	} {
		t.Run(c.reason, func(t *testing.T) {
			t.Parallel()
			r, address, path := promoted(t, seedLater(t))
			original := "- original: " + judged.String()
			if !strings.Contains(read(t, path), original) {
				t.Fatalf("setup: promoted follow-up lacks %q:\n%s", original, read(t, path))
			}

			closed, refused, message := readyClose(t, r, address, c.reason, c.kept, c.note)

			if refused || closed != address {
				t.Fatalf("close = %q refused=%v %q", closed, refused, message)
			}
			text := read(t, path)
			if !strings.Contains(text, c.want) || !strings.Contains(text, original) || strings.Contains(text, "- reason: promoted") {
				t.Errorf("archived ticket = %s, want the resolution %q and %q", text, c.want, original)
			}
			if _, err := os.Stat(readyEpicDir(r)); !os.IsNotExist(err) {
				t.Errorf("stat of the emptied Ready epic: %v, want it gone", err)
			}
		})
	}
}

// The Ready epic page names a follow-up by its original address, which the Ready ticket made from it
// also holds.
func TestReadyClose_TheOriginalAddressReachesTheArchivedFollowUp(t *testing.T) {
	t.Parallel()
	r, _, path := promoted(t, nil)

	_, refused, message := readyClose(t, r, judged.String(), "obsolete", "", "")

	if refused {
		t.Fatalf("refused: %s", message)
	}
	if text := read(t, path); !strings.Contains(text, "- reason: obsolete") {
		t.Errorf("archived follow-up = %s, want the reason obsolete", text)
	}
}

func TestReadyClose_ADuplicateWithoutAKeepableTicketChangesNothing(t *testing.T) {
	t.Parallel()
	for name, kept := range map[string]string{
		"no address":       "",
		"off the set":      "proj:nowhere/01",
		"the ready ticket": "proj:ready-follow-ups/02",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r, address, path := promoted(t, nil)
			before, epicBefore := read(t, path), read(t, filepath.Join(readyEpicDir(r), "ticket.md"))

			closed, refused, _ := readyClose(t, r, address, "duplicate", kept, "")

			if !refused || closed != "" {
				t.Errorf("closed=%q refused=%v, want a refusal", closed, refused)
			}
			if got := read(t, path); got != before {
				t.Errorf("archived follow-up changed:\n%s", got)
			}
			if _, err := os.Stat(ticketPath(r.h.TicketStore, "ready-follow-ups", "02", "first")); err != nil {
				t.Errorf("a ready ticket left its place: %v", err)
			}
			if got := read(t, filepath.Join(readyEpicDir(r), "ticket.md")); got != epicBefore {
				t.Errorf("epic changed:\n%s", got)
			}
		})
	}
}

func TestReadyMove_IntoABacklogMakesAnOpenGrillingTicketWithTheNote(t *testing.T) {
	t.Parallel()
	r, address, path := promoted(t, seedLater(t))

	moved, refused, message := readyMove(t, r, address, "later", "decide this")

	if refused || moved == "" {
		t.Fatalf("move = %q refused=%v %q", moved, refused, message)
	}
	if !strings.HasPrefix(moved, "proj:later/") {
		t.Errorf("moved to %q, want the later Backlog", moved)
	}
	files, _ := filepath.Glob(filepath.Join(r.h.TicketStore, "proj", "later", "issues", "*-judged.md"))
	if len(files) != 1 {
		t.Fatalf("later holds %q, want the moved follow-up", files)
	}
	tk, err := schema.ParseTicket(files[0])
	if err != nil || tk.Type != schema.TypeGrilling || tk.Status != schema.StatusOpen {
		t.Fatalf("moved ticket = %+v (err %v), want an open grilling ticket", tk, err)
	}
	text := read(t, files[0])
	if note := schema.Section(text, "Note"); !strings.Contains(note, "decide this") {
		t.Errorf("Note = %q, want the person's note", note)
	}
	if strings.Contains(text, "- reason: promoted") {
		t.Errorf("moved ticket keeps the promoted reason:\n%s", text)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("stat of the archived follow-up: %v, want it moved away", err)
	}
	if _, err := os.Stat(readyEpicDir(r)); !os.IsNotExist(err) {
		t.Errorf("stat of the emptied Ready epic: %v, want it gone", err)
	}
}

func TestReadyMove_AProjectWithoutABacklogGetsTheDefaultOne(t *testing.T) {
	t.Parallel()
	r, address, _ := promoted(t, nil)
	ctx := context.Background()

	choices, err := r.h.Client.Judges.BacklogChoices(ctx, address)
	if err != nil || !slices.Equal(choices.Backlogs, []string{"backlog"}) {
		t.Fatalf("choices = %+v (err %v), want the default backlog", choices, err)
	}
	if _, err := os.Stat(filepath.Join(r.h.TicketStore, "proj", "backlog")); err == nil {
		t.Fatal("listing the choices created the Backlog")
	}

	moved, refused, message := readyMove(t, r, address, "", "")

	if refused || !strings.HasPrefix(moved, "proj:backlog/") {
		t.Fatalf("move = %q refused=%v %q, want it in the default Backlog", moved, refused, message)
	}
	if names, err := tickets.BacklogNames(filepath.Join(r.h.TicketStore, "proj")); err != nil || !slices.Equal(names, []string{"backlog"}) {
		t.Errorf("backlogs = %q (err %v), want the default one", names, err)
	}
}

func TestReadyActions_RefuseAQueuedEpicAlsoAfterItLeftTheQueue(t *testing.T) {
	t.Parallel()
	r, address, path := promoted(t, seedLater(t))
	epic := readyEpicDir(r)
	if err := epicstamp.StampEpicFields(epic, map[string]any{"queued_at": "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if err := readyepic.MarkQueued(epic); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		before := read(t, path)
		if closed, refused, _ := readyClose(t, r, address, "fixed", "", ""); !refused || closed != "" {
			t.Errorf("%s: close = %q refused=%v, want a refusal", when, closed, refused)
		}
		if moved, refused, _ := readyMove(t, r, address, "later", ""); !refused || moved != "" {
			t.Errorf("%s: move = %q refused=%v, want a refusal", when, moved, refused)
		}
		if got := read(t, path); got != before {
			t.Errorf("%s: archived follow-up changed:\n%s", when, got)
		}
	}

	check("queued")

	// Out of the queue: the epic has run and merged, but it was queued once.
	if err := epicstamp.StampEpicFields(epic, map[string]any{"merged_at": "2026-01-02T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	check("merged")
}

func TestReadyActions_RefuseAFollowUpThatIsStillOpen(t *testing.T) {
	t.Parallel()
	r := start(t, nil)
	before := read(t, judgedPath(r.h.TicketStore))

	if closed, refused, _ := readyClose(t, r, judged.String(), "fixed", "", ""); !refused || closed != "" {
		t.Errorf("close = %q refused=%v, want a refusal", closed, refused)
	}
	if moved, refused, _ := readyMove(t, r, judged.String(), "", ""); !refused || moved != "" {
		t.Errorf("move = %q refused=%v, want a refusal", moved, refused)
	}
	if got := read(t, judgedPath(r.h.TicketStore)); got != before {
		t.Errorf("open follow-up changed:\n%s", got)
	}
}
