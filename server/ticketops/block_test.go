package ticketops_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

const blockAddr = "proj:epic/01"

// liveBlockFixture is ticket 01 in a running iteration: its fake agent's turn
// stays open until the test ends. It returns the iteration worktree.
func liveBlockFixture(t *testing.T) (*servertest.SchedFixture, string) {
	t.Helper()
	cwds := make(chan string, 1)
	release := make(chan struct{})
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{
		"01": {},
		"02": {Status: "done"},
		"03": {Status: "cancelled"},
		"04": {},
		"05": {BlockedBy: []string{"01"}},
	}, func(_ *servertest.SchedFixture, p *servertest.Turn, id string) {
		if id == "01" {
			cwds <- p.Cwd
		}
		<-release
	})
	t.Cleanup(sync.OnceFunc(func() { close(release) }))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	f.QueueEpic(ctx, t, "01")
	select {
	case cwd := <-cwds:
		return f, cwd
	case <-ctx.Done():
		t.Fatal("ticket 01 never took a turn")
		return nil, ""
	}
}

// stored is the ticket file and its log, to show a refusal wrote neither.
func stored(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(ticketlog.LogPath(path))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(body) + "\x00" + string(log)
}

func assertBlockRefused(t *testing.T, h *servertest.Harness, path, addr, on, reason string) string {
	t.Helper()
	before := stored(t, path)
	res, err := h.Client.Tickets.Block(context.Background(), addr, on)
	if err != nil || !res.Refused || res.Reason != reason {
		t.Fatalf("block = %+v, %v; want refusal %s", res, err, reason)
	}
	if after := stored(t, path); after != before {
		t.Errorf("a refused block wrote to the ticket:\n%s", after)
	}
	return res.Message
}

func TestBlock_RefusesWithoutALiveCommittingIteration(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, epic string
		opts       servertest.TicketOpts
		commitless bool
		reason     string
	}{
		{name: "open", opts: servertest.TicketOpts{}, reason: wire.ReasonNotClaimed},
		{name: "no live iteration", opts: servertest.TicketOpts{Status: "claimed"}, reason: wire.ReasonIterationNotLive},
		{name: "commitless flag", opts: servertest.TicketOpts{Status: "claimed"}, commitless: true, reason: wire.ReasonNotCommitting},
		{name: "verify", opts: servertest.TicketOpts{Status: "claimed", Type: "verify"}, reason: wire.ReasonNotCommitting},
		{name: "code review", opts: servertest.TicketOpts{Status: "claimed", Type: "code-review"}, reason: wire.ReasonNotCommitting},
		{name: "merge", opts: servertest.TicketOpts{Status: "claimed", Type: "merge"}, reason: wire.ReasonNotCommitting},
		{name: "prompt", opts: servertest.TicketOpts{Status: "claimed", Type: "prompt"}, reason: wire.ReasonNotCommitting},
		{name: "one-off", epic: "one-offs", opts: servertest.TicketOpts{Status: "claimed"}, reason: wire.ReasonNotCommitting},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			epic := tc.epic
			if epic == "" {
				epic = "epic-a"
			}
			store := t.TempDir()
			servertest.WriteTicketWith(t, store, "proj", epic, "01", "first", tc.opts)
			servertest.WriteTicketWith(t, store, "proj", epic, "02", "second", servertest.TicketOpts{})
			servertest.SetProjectRepo(t, store, "proj", t.TempDir())
			path := filepath.Join(store, "proj", epic, "issues", "01-first.md")
			if tc.commitless {
				if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.Commitless = true }); err != nil {
					t.Fatal(err)
				}
			}
			h := servertest.StartWithStore(t, store)
			assertBlockRefused(t, h, path, "proj:"+epic+"/01", "proj:"+epic+"/02", tc.reason)
		})
	}
}

// A report is logged before iteration_status is set, so the second write can
// fail and leave the event alone.
func TestBlock_RetriesAReportThatNeverSetTheStatus(t *testing.T) {
	t.Parallel()
	f, _ := liveBlockFixture(t)
	path := f.TicketFile(t, "01")
	if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventIterationBlocked, Blocker: "proj:epic/05"}); err != nil {
		t.Fatal(err)
	}
	const on = "proj:epic/04"
	res, err := f.H.Client.Tickets.Block(context.Background(), blockAddr, on)
	if err != nil || res.Refused {
		t.Fatalf("block = %+v, %v", res, err)
	}
	tk, err := schema.ParseTicket(path)
	if err != nil || tk.IterationStatus != schema.IterationStatusBlocked {
		t.Errorf("iteration_status = %q, %v", tk.IterationStatus, err)
	}
	// The release takes its blocker from the latest report.
	if evs := askLog(t, path); evs[len(evs)-1].Blocker != on {
		t.Errorf("latest event = %+v, want blocker %s", evs[len(evs)-1], on)
	}
	assertBlockRefused(t, f.H, path, blockAddr, on, wire.ReasonBlockReported)
}

func TestBlock_LiveIteration(t *testing.T) {
	t.Parallel()
	f, cwd := liveBlockFixture(t)
	path := f.TicketFile(t, "01")
	const on = "proj:epic/04"
	base := servertest.GitOut(t, cwd, "rev-parse", "HEAD")
	branch := servertest.GitOut(t, cwd, "branch", "--show-current")
	refuse := func(t *testing.T, on, reason string) string {
		t.Helper()
		return assertBlockRefused(t, f.H, path, blockAddr, on, reason)
	}

	for _, tc := range []struct{ name, on, reason, message string }{
		{"missing", "", wire.ReasonBlockerRequired, "--on"},
		{"malformed", "nonsense", wire.ReasonInvalidAddress, "nonsense"},
		{"unknown", "proj:epic/99", wire.ReasonBlockerUnknown, "99"},
		{"itself", blockAddr, wire.ReasonBlockerSelf, "itself"},
		{"other epic", "proj:other/04", wire.ReasonBlockerOtherEpic, "own epic"},
		{"done", "proj:epic/02", wire.ReasonBlockerDone, "update your branch and carry on"},
		{"cancelled", "proj:epic/03", wire.ReasonBlockerCancelled, "cancelled"},
		{"cycle", "proj:epic/05", wire.ReasonBlockedByCycle, "cycle"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if msg := refuse(t, tc.on, tc.reason); !strings.Contains(msg, tc.message) {
				t.Errorf("message = %q, want %q in it", msg, tc.message)
			}
		})
	}

	t.Run("already in blocked_by", func(t *testing.T) {
		setBlockedBy := func(ids []schema.TicketID) {
			t.Helper()
			if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.BlockedBy = ids }); err != nil {
				t.Fatal(err)
			}
		}
		setBlockedBy([]schema.TicketID{"04"})
		defer setBlockedBy(nil)
		refuse(t, on, wire.ReasonAlreadyBlockedBy)
	})

	for _, detached := range []bool{false, true} {
		name := "commit on the branch"
		if detached {
			name = "commit on a detached HEAD"
		}
		t.Run(name, func(t *testing.T) {
			if detached {
				servertest.GitOut(t, cwd, "checkout", "-q", "--detach")
			}
			testutil.WriteFile(t, cwd, "work.txt", "work")
			testutil.CommitAll(t, cwd, "work")
			defer func() {
				servertest.GitOut(t, cwd, "checkout", "-q", branch)
				servertest.GitOut(t, cwd, "reset", "-q", "--hard", base)
			}()
			if msg := refuse(t, on, wire.ReasonIterationHasCommits); !strings.Contains(msg, "finish, fork") {
				t.Errorf("message = %q", msg)
			}
			if detached && servertest.GitOut(t, cwd, "rev-parse", branch) != base {
				t.Error("a refused block moved the iteration branch")
			}
		})
	}

	t.Run("dirty worktree", func(t *testing.T) {
		testutil.WriteFile(t, cwd, "stray.txt", "stray")
		defer os.Remove(filepath.Join(cwd, "stray.txt"))
		if msg := refuse(t, on, wire.ReasonWorktreeDirty); !strings.Contains(msg, "stray.txt") {
			t.Errorf("message = %q, want the file listed", msg)
		}
	})

	t.Run("open question", func(t *testing.T) {
		if _, err := ticketlog.AppendLog(path, ticketlog.LogEvent{Type: ticketlog.EventPauseQuestion, By: "agent", Summary: "which?", Handoff: "h"}); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := ticketlog.CloseOpenQuestion(path, "test"); err != nil {
				t.Fatal(err)
			}
		}()
		refuse(t, on, wire.ReasonQuestionOpen)
	})

	// Last: a recorded report refuses every later call.
	t.Run("records the report only", func(t *testing.T) {
		before, err := schema.ParseTicket(path)
		if err != nil {
			t.Fatal(err)
		}
		logged := len(askLog(t, path))
		res, err := f.H.Client.Tickets.Block(context.Background(), blockAddr, on)
		if err != nil || res.Refused {
			t.Fatalf("block = %+v, %v", res, err)
		}
		evs := askLog(t, path)
		if len(evs) != logged+1 {
			t.Fatalf("log grew by %d events, want 1", len(evs)-logged)
		}
		if ev := evs[len(evs)-1]; ev.Type != ticketlog.EventIterationBlocked || ev.Blocker != on {
			t.Errorf("event = %+v", ev)
		}
		after, err := schema.ParseTicket(path)
		if err != nil {
			t.Fatal(err)
		}
		if after.IterationStatus != schema.IterationStatusBlocked {
			t.Errorf("iteration_status = %q", after.IterationStatus)
		}
		if after.Status != before.Status || !slices.Equal(after.BlockedBy, before.BlockedBy) {
			t.Errorf("status %q -> %q, blocked_by %v -> %v", before.Status, after.Status, before.BlockedBy, after.BlockedBy)
		}
		if _, err := os.Stat(cwd); err != nil {
			t.Errorf("worktree: %v", err)
		}
		refuse(t, on, wire.ReasonBlockReported)
	})
}
