package mockreview_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server/servertest"
	wirereview "github.com/elentok/gx/server/wire/mockreview"
	reviewdata "github.com/elentok/gx/tickets/mockreview"
	"github.com/elentok/gx/tickets/schema"
)

func mustFailFinish(t *testing.T, h *servertest.Harness) {
	t.Helper()
	if _, err := finish(t, h); err == nil {
		t.Fatal("finish succeeded, want an error")
	}
}

// block puts a directory where finish has to write a file.
func block(t *testing.T, path string) (unblock func()) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
}

// wantOneSet checks that the epic holds exactly the returned fix tickets, none
// still held back, and that the review waits on them.
func wantOneSet(t *testing.T, epicDir string, ids []string, count int) {
	t.Helper()
	fixes, review := fixTickets(t, epicDir)
	var got []string
	for _, tk := range fixes {
		got = append(got, tk.Identifier)
		if slices.Contains(tk.BlockedBy, review.Identifier) {
			t.Errorf("ticket %s is still blocked by the review ticket", tk.Identifier)
		}
	}
	if len(ids) != count || !slices.Equal(got, ids) {
		t.Errorf("fix tickets = %v, finish returned %v, want %d", got, ids, count)
	}
	if review.Status != string(schema.StatusOpen) || !slices.Equal(review.BlockedBy, ids) {
		t.Errorf("review is %q blocked by %v, want open blocked by %v", review.Status, review.BlockedBy, ids)
	}
	data, err := reviewdata.Load(epicDir)
	if err != nil {
		t.Fatal(err)
	}
	round := data.Rounds[len(data.Rounds)-1]
	if !round.Finished || round.Reopening || !slices.Equal(data.FixTickets, ids) {
		t.Errorf("finished = %v, reopening = %v, data's fix tickets = %v", round.Finished, round.Reopening, data.FixTickets)
	}
}

func TestFinish_RepeatedAfterAFailedReopenKeepsOneSet(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a")))
	_, review := fixTickets(t, epicDir)
	unblock := block(t, review.FilePath()+".lock")
	mustFailFinish(t, h)
	unblock()

	ids := mustFinish(t, h)

	wantOneSet(t, epicDir, ids, 1)
}

func TestFinish_AFailedDataWriteLeavesNoTicket(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a")))
	restore := func() {
		if err := os.Chmod(epicDir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(epicDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(restore)

	mustFailFinish(t, h)

	if fixes, _ := fixTickets(t, epicDir); len(fixes) != 0 {
		t.Errorf("a failed finish left %d fix tickets", len(fixes))
	}
	restore()
	wantOneSet(t, epicDir, mustFinish(t, h), 1)
}

func TestFinish_AFailedLaterTicketRemovesTheEarlierOnes(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a"), groupOf("g2", "b")))
	unblock := block(t, filepath.Join(epicDir, "issues", "03-fix-mock.md"))

	mustFailFinish(t, h)

	if fixes, _ := fixTickets(t, epicDir); len(fixes) != 0 {
		t.Errorf("a failed finish left %d fix tickets", len(fixes))
	}
	unblock()
	wantOneSet(t, epicDir, mustFinish(t, h), 2)
}

func TestFinish_ReplacesTheTicketsOfAStopBeforeTheSave(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, fixAll(groupOf("g1", "a")))
	store := filepath.Dir(filepath.Dir(epicDir))
	servertest.WriteTicketWith(t, store, "proj", "epic", "02", "fix-mock", servertest.TicketOpts{BlockedBy: []string{"01"}})

	ids := mustFinish(t, h)

	wantOneSet(t, epicDir, ids, 1)
}

func TestFinish_CompletesAFinishThatStoppedAfterTheSave(t *testing.T) {
	t.Parallel()
	h, epicDir := reviewEpicAt(t, waiting, func(d *reviewdata.Data) {
		fixAll(groupOf("g1", "a"))(d)
		round := &d.Rounds[0]
		round.Finished, round.Reopening, round.FixTickets = true, true, []string{"02"}
		d.FixTickets = []string{"02"}
	})
	store := filepath.Dir(filepath.Dir(epicDir))
	servertest.WriteTicketWith(t, store, "proj", "epic", "02", "fix-mock", servertest.TicketOpts{BlockedBy: []string{"01"}})
	if got := read(t, h); got.State != wirereview.StateWaiting {
		t.Errorf("state = %q, want waiting", got.State)
	}

	ids := mustFinish(t, h)

	wantOneSet(t, epicDir, ids, 1)
}
