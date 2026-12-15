package launchtest_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// Large: a released blocked ticket could restart without the blocker's commit, which needs real worktrees and a real merge of the blocker.
func TestBlockRelease_ClaimedAgainOnceTheBlockerLands(t *testing.T) {
	t.Parallel()
	finish01 := make(chan struct{})
	release01 := sync.OnceFunc(func() { close(finish01) })
	var mu sync.Mutex
	turns02 := 0
	// What 02's second turn found: 01's status, and whether its commit is there.
	var blockerStatus schema.Status
	var holdsBlockerWork bool
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}, "02": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			if id == "01" {
				<-finish01
				servertest.CommitWork(t, p, id)
				return
			}
			mu.Lock()
			turns02++
			first := turns02 == 1
			mu.Unlock()
			if first {
				// The turn can start before the server tracks the run.
				servertest.WaitFor(t, 20*time.Second, "the block verb to be accepted", func() bool {
					res, err := f.H.Client.Tickets.Block(context.Background(), "proj:epic/02", "proj:epic/01")
					if err != nil || (res.Refused && res.Reason != wire.ReasonIterationNotLive) {
						t.Errorf("block = %+v, %v", res, err)
						return true
					}
					return !res.Refused
				})
				return
			}
			blocker, err := schema.ParseTicket(f.TicketFile(t, "01"))
			_, statErr := os.Stat(filepath.Join(p.Cwd, "01.txt"))
			mu.Lock()
			blockerStatus, holdsBlockerWork = blocker.Status, err == nil && statErr == nil
			mu.Unlock()
			servertest.CommitWork(t, p, id)
		}, func(c *server.Config) { c.MaxAgentsPerRoot = 2 })
	t.Cleanup(release01)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	evs := f.QueueEpic(ctx, t, "01")

	path := f.TicketFile(t, "02")
	servertest.WaitFor(t, 30*time.Second, "02 to be released", func() bool {
		tk, err := schema.ParseTicket(path)
		return err == nil && tk.Status == schema.StatusOpen && slices.Equal(tk.BlockedBy, []schema.TicketID{"01"})
	})
	release01()
	servertest.WaitForEvent(ctx, t, evs, wire.EventTicketDone, "proj:epic/02")

	mu.Lock()
	defer mu.Unlock()
	if turns02 != 2 || blockerStatus != schema.StatusDone || !holdsBlockerWork {
		t.Errorf("02 turns = %d, blocker at its second = %q, holds 01's commit = %v", turns02, blockerStatus, holdsBlockerWork)
	}
	f.AssertMerged(t, "01", "02")
}

// reportBlock writes what `gx tickets block --on 02` records on ticket 01.
func reportBlock(t *testing.T, ticketPath string) {
	t.Helper()
	if _, err := ticketlog.AppendLog(ticketPath, ticketlog.LogEvent{Type: ticketlog.EventIterationBlocked, Blocker: "proj:epic-a/02"}); err != nil {
		t.Fatal(err)
	}
	if err := schema.UpdateTicket(ticketPath, func(tk *schema.Ticket) { tk.IterationStatus = schema.IterationStatusBlocked }); err != nil {
		t.Fatal(err)
	}
}

func TestReclaim_BlockReportIsSettled(t *testing.T) {
	t.Parallel()
	// restart leaves ticket 01 holding a block report under a runner in the
	// given state, then restarts the server.
	restart := func(t *testing.T, runner string, verdict nativerunner.Verdict, work func(wtPath string)) (store, repo, wtPath, path string) {
		t.Helper()
		store, repo = t.TempDir(), testutil.TempRepo(t)
		servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
		servertest.WriteTicket(t, store, "proj", "epic-a", "02", "second", "")
		servertest.SetProjectRepo(t, store, "proj", repo)
		fake := servertest.NewHeadlessFake(verdict)
		h := servertest.StartWithStore(t, store, servertest.WithRunnerFor(fake, func(name, _ string) agentrunner.Runner {
			if name == fake.Name() {
				return fake
			}
			return nil
		}))
		wtPath, path = leaveIterationWith(t, h, store, repo, "fake", work)
		reportBlock(t, path)
		if verdict == nativerunner.VerdictLive {
			if _, err := fake.Start(agentrunner.StartOptions{Label: "epic-a-iter-01", Cwd: wtPath}); err != nil {
				t.Fatal(err)
			}
		}
		stampRun(t, h, runner, deadSession(true))
		// An agent kept alive after asking settles too.
		markWaiting(t, h, time.Now().Add(-time.Hour))
		h.Restart(t)
		return store, repo, wtPath, path
	}
	released := []struct {
		name, runner string
		verdict      nativerunner.Verdict
	}{
		{"live agent", "fake", nativerunner.VerdictLive},
		{"dead agent", "fake", nativerunner.VerdictDied},
		{"removed runner", "gone", nativerunner.VerdictLive},
	}
	for _, tc := range released {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, repo, wtPath, path := restart(t, tc.runner, tc.verdict, noWorkIn)
			waitFor(t, func() bool {
				logged, _, _ := runlog.ReadEvents(filepath.Join(store, "proj"), "epic-a")
				return slices.ContainsFunc(logged, func(ev runlog.Event) bool { return ev.Type == string(events.ClaimReleased) })
			})
			tk, err := schema.ParseTicket(path)
			if err != nil || tk.Status != schema.StatusOpen || !slices.Equal(tk.BlockedBy, []schema.TicketID{"02"}) {
				t.Errorf("status %q, blocked_by %v, %v", tk.Status, tk.BlockedBy, err)
			}
			if _, err := os.Stat(wtPath); !os.IsNotExist(err) {
				t.Errorf("worktree still there: %v", err)
			}
			if _, err := git.RevParse(repo, "ralph-loop/epic-a-item-01"); err == nil {
				t.Error("iteration branch still there")
			}
		})
	}
	t.Run("dead agent with an edit", func(t *testing.T) {
		t.Parallel()
		_, _, wtPath, path := restart(t, "fake", nativerunner.VerdictDied, func(p string) { editAgentWork(t, p) })
		waitStatus(t, path, schema.StatusLegacyRepair)
		if body, _ := os.ReadFile(path); !strings.Contains(string(body), "agent.txt") {
			t.Errorf("pause does not name the file:\n%s", body)
		}
		if _, err := os.Stat(wtPath); err != nil {
			t.Errorf("worktree gone: %v", err)
		}
	})
	for _, tc := range []struct{ name, runner string }{
		{"dead agent with a detached commit", "fake"},
		{"removed runner with a detached commit", "gone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, _, wtPath, path := restart(t, tc.runner, nativerunner.VerdictDied, func(p string) { commitDetachedWork(t, p) })
			waitStatus(t, path, schema.StatusLegacyRepair)
			if _, err := os.Stat(filepath.Join(wtPath, "agent.txt")); err != nil {
				t.Errorf("detached commit's worktree gone: %v", err)
			}
		})
	}
}

func noWorkIn(string) {}
