package loginflows_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/claudelogin"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/claudefake"
)

const holdGrace = 500 * time.Millisecond

// slotRig is a one-slot server whose Claude turns end in a login error while the
// test request hangs, so each run stays in a Login hold. A Codex turn stays open.
type slotRig struct {
	f    *servertest.SchedFixture
	fake *claudefake.Fake
	ctx  context.Context
	// codex gets the Codex turn, continued the registry as the "continue" turn
	// of epic/01 finds it.
	codex     chan codexTurn
	continued chan slots
}

type codexTurn struct {
	started time.Time
	cwd     string
}

type slots struct {
	count    int
	released bool
}

func startSlotRig(t *testing.T, maxReleased int, setup ...func(*server.Config)) slotRig {
	t.Helper()
	r := slotRig{fake: claudefake.New(t), codex: make(chan codexTurn, 1), continued: make(chan slots, 1)}
	// Without the fake on PATH the launch finds the machine's own codex.
	codexOnPath := servertest.WithEnv("PATH=" + servertest.FakeCodexDir(t) + string(os.PathListSeparator) + os.Getenv("PATH"))
	r.f = servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {}},
		func(f *servertest.SchedFixture, p *servertest.Turn, _ string) {
			switch {
			case strings.Contains(p.Cwd, "epic-codex"):
				servertest.CommitWork(t, p, "codex")
				servertest.ReportIteration(t, filepath.Join(f.Store, "proj", "epic-codex", "issues", "01-other.md"), "finished")
				// A fake Codex turn stays open until the test ends it.
				r.codex <- codexTurn{started: time.Now(), cwd: p.Cwd}
			case p.Text == "continue":
				run, _ := f.H.Server.Registry().Tracked(heldAddress)
				r.continued <- slots{count: f.H.Server.Registry().Count(), released: run.SlotReleased}
				p.Transcript("done")
				rigs.ReportFinished(t, f, "01")
			default:
				servertest.CommitWork(t, p, "01")
				// The login hears one error line only once, by its uuid.
				rigs.EndTurnWith(t, f.H, p, strings.Replace(rigs.APIError401, `"e1"`, strconv.Quote(p.Cwd), 1))
			}
		}, rigs.WatchLogin(r.fake), codexOnPath, func(c *server.Config) {
			c.MaxAgents = 1
			c.WaitingSlotGrace = holdGrace
			c.MaxReleasedAgents = maxReleased
			for _, s := range setup {
				s(c)
			}
		})
	rigs.WaitLoginKnown(t, r.f.H)
	rigs.HangTests(r.fake)
	ctx, cancel := context.WithTimeout(context.Background(), rigs.DetectWait)
	t.Cleanup(cancel)
	r.ctx = ctx
	return r
}

func (r slotRig) queueRoot(t *testing.T, epic, harness string) {
	t.Helper()
	servertest.WriteTicket(t, r.f.Store, "proj", epic, "01", "other", "")
	// The running server indexes the new ticket a moment after the write.
	servertest.WaitState(t, rigs.DetectWait, "the queue takes "+epic, func() (bool, string) {
		res, err := r.f.H.Client.Queue.Add(r.ctx, "proj:"+epic+"/01", harness)
		return err == nil && !res.Refused, fmt.Sprintf("%s, %v", res.Message, err)
	})
}

// waitHeld waits for the Login hold of the run at address and returns its start.
func (r slotRig) waitHeld(t *testing.T, address string) (since time.Time) {
	t.Helper()
	servertest.WaitState(t, rigs.DetectWait, "a Login hold of "+address, func() (bool, string) {
		run, ok := r.f.H.Server.Registry().Tracked(address)
		if run.LoginHold == nil {
			return false, fmt.Sprintf("tracked %v, no hold", ok)
		}
		since = run.LoginHold.Since
		return true, ""
	})
	return since
}

func (r slotRig) released(address string) bool {
	run, _ := r.f.H.Server.Registry().Tracked(address)
	return run.SlotReleased
}

// Large: a held run could keep its slot and starve the queue, or wait for a free one to continue; only the real
// scheduler hands the slot over and back.
func TestSlotRelease_LoginHoldFreesTheSlotAndTakesItBack(t *testing.T) {
	t.Parallel()
	r := startSlotRig(t, 5)
	evs := r.f.QueueEpic(r.ctx, t, "01")
	since := r.waitHeld(t, heldAddress)

	r.queueRoot(t, "epic-codex", "codex")

	var codex codexTurn
	select {
	case codex = <-r.codex:
		if waited := codex.started.Sub(since); waited < holdGrace {
			t.Errorf("the queued ticket started %s into the hold, before the grace %s", waited, holdGrace)
		}
	case <-r.ctx.Done():
		t.Fatalf("the queued ticket never started; held run released = %v", r.released(heldAddress))
	}
	if !r.released(heldAddress) {
		t.Error("the held run did not release its slot")
	}

	failThenKeepHeld(r.ctx, t, r.f.H, r.fake, claudefake.APILoggedOut, claudelogin.StateLoggedOut)
	succeedTest(r.ctx, t, r.f.H, r.fake)

	select {
	case got := <-r.continued:
		// Both runs count, over the one-slot limit.
		if want := (slots{count: 2}); got != want {
			t.Errorf("at the continue turn = %+v, want %+v", got, want)
		}
	case <-r.ctx.Done():
		t.Fatal("no continue prompt")
	}
	servertest.WaitForEvent(r.ctx, t, evs, wire.EventRootCompleted, "")
	// A Codex turn still open at the end stalls the server's stop.
	rigs.EndCodexTurnWith(t, r.f.H, codex.cwd, "{}")
	rigs.WaitFileHas(t, filepath.Join(r.f.Store, "proj", "epic-codex", "issues", "01-*.md"), "status: done")
}

// Large: the scheduler could start a queued ticket past the cap on released slots; the registry's unit test
// counts releases, not what the scheduler then claims.
func TestSlotRelease_LoginHoldStopsAtTheReleaseCap(t *testing.T) {
	t.Parallel()
	r := startSlotRig(t, 1)
	r.f.QueueEpic(r.ctx, t, "01")
	r.waitHeld(t, heldAddress)
	// It can only start in the slot the first hold frees.
	r.queueRoot(t, "epic-b", "claude")
	since := r.waitHeld(t, "proj:epic-b/01")

	r.queueRoot(t, "epic-codex", "codex")

	// negative wait: past the second hold's grace, a release would show within a
	// few ticks
	select {
	case <-r.codex:
		t.Error("the queued ticket started past the release cap")
	case <-time.After(time.Until(since.Add(holdGrace)) + 500*time.Millisecond):
	}
	if first, second := r.released(heldAddress), r.released("proj:epic-b/01"); !first || second {
		t.Errorf("released = %v, %v; want only the first held run", first, second)
	}
}
