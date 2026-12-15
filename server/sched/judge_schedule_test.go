package sched_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets"
)

// judgeFixture is one ticket of a judge scheduling test. An empty created makes
// an ordinary ticket; otherwise it is a judge with a record.
type judgeFixture struct {
	addr    string
	created string
}

// judgeHarness starts a server whose agents stay running, with the queue paused
// and every fixture queued in order, so the first claim pass sees them all.
// vcs "none" keeps the project "proj" free of worktrees.
func judgeHarness(t *testing.T, fixtures []judgeFixture, projectJSON map[string]string, cfg func(*server.Config)) (*servertest.Harness, *runnerfake.Runner, context.Context) {
	t.Helper()
	store := t.TempDir()
	repos := map[string]bool{}
	for _, f := range fixtures {
		a, err := tickets.ParseAddress(f.addr, tickets.AddressContext{})
		if err != nil {
			t.Fatal(err)
		}
		opts := servertest.TicketOpts{}
		if f.created != "" {
			opts = servertest.TicketOpts{Type: "judge", CreatedAt: f.created}
		}
		servertest.WriteTicketWith(t, store, a.Project, a.Epic, a.ID, "t"+a.ID, opts)
		if !repos[a.Project] {
			repos[a.Project] = true
			if err := servertest.WriteProjectRepo(store, a.Project, testutil.TempRepo(t), projectJSON[a.Project]); err != nil {
				t.Fatal(err)
			}
		}
	}
	fake := runnerfake.NewRunner()
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), func(c *server.Config) {
		c.ClaudeVersion = func([]string) string { return "2.1.328 (Claude Code)" }
		cfg(c)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	if res, err := h.Client.Queue.Pause(ctx); err != nil || res.Refused {
		t.Fatalf("pause: %+v, %v", res, err)
	}
	for _, f := range fixtures {
		if f.created != "" {
			judge, _ := tickets.ParseAddress(f.addr, tickets.AddressContext{})
			followUp := tickets.Address{Project: judge.Project, Epic: "follow-ups", ID: "07"}
			if err := judges.New(judges.Deps{StateDir: h.StateDir}).Create(judge, followUp, ""); err != nil {
				t.Fatal(err)
			}
		}
		queueRoots(t, h, ctx, f.addr)
	}
	return h, fake, ctx
}

func resumeQueue(t *testing.T, h *servertest.Harness, ctx context.Context) {
	t.Helper()
	if res, err := h.Client.Queue.Resume(ctx); err != nil || res.Refused {
		t.Fatalf("resume: %+v, %v", res, err)
	}
}

// changeSettings applies a live settings edit, as a config reload does.
func changeSettings(h *servertest.Harness, change func(*server.Settings)) {
	next := *h.Server.Settings().Load()
	change(&next)
	h.Server.Settings().Store(&next)
}

// oneOffJudges is n judges of proj's one-offs epic, oldest first.
func oneOffJudges(ids ...string) []judgeFixture {
	var out []judgeFixture
	for _, id := range ids {
		out = append(out, judgeFixture{"proj:" + queue.OneOffsEpic + "/" + id, "2026-01-" + id + "T00:00:00Z"})
	}
	return out
}

const (
	judge1 = "proj:one-offs/01"
	judge2 = "proj:one-offs/02"
	judge3 = "proj:one-offs/03"
)

// Large: a unit test cannot see a live judge limit edit applying while the one-off limit is ignored.
func TestJudgeSchedule_JudgeLimitIsLiveAndIgnoresTheOneOffLimit(t *testing.T) {
	t.Parallel()
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03", "04", "05"), map[string]string{"proj": `,"vcs":"none"`}, func(c *server.Config) {
		c.MaxAgents, c.MaxOneOffAgents = 10, 1
	})
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1, judge2)
	settled(t, h, judge1, judge2)
	ex, err := h.Client.Reads.Explain(ctx, judge3)
	if err != nil || ex.Verdict != wire.VerdictConcurrencyCap || ex.Reason != "judge cap 2/2" {
		t.Errorf("held judge explain = %+v, %v; want the judge cap alone", ex, err)
	}

	changeSettings(h, func(s *server.Settings) { s.MaxJudges = 3 })
	waitRuns(t, h, judge1, judge2, judge3)
	settled(t, h, judge1, judge2, judge3)

	// Running judges leave the one-off cap free for a queued one-off.
	servertest.WriteTicket(t, h.TicketStore, "proj", queue.OneOffsEpic, "06", "plain", "")
	h.Server.Rescan()
	queueRoots(t, h, ctx, "proj:one-offs/06")
	waitRuns(t, h, judge1, judge2, judge3, "proj:one-offs/06")
}

func TestJudgeSchedule_ProjectAndGlobalLimitsCapJudges(t *testing.T) {
	t.Parallel()
	const created = "2026-01-01T00:00:00Z"
	// The ids differ across projects: an agent's name does not carry its project.
	h, _, ctx := judgeHarness(t, []judgeFixture{
		{"capped:one-offs/01", created}, {"capped:one-offs/02", created},
		{"proj:one-offs/03", created}, {"proj:one-offs/04", created}, {"proj:one-offs/05", created},
	}, map[string]string{"capped": `,"vcs":"none","max-agents":1`, "proj": `,"vcs":"none"`}, func(c *server.Config) {
		c.MaxAgents, c.MaxJudges = 3, 5
	})
	resumeQueue(t, h, ctx)
	want := []string{"capped:one-offs/01", "proj:one-offs/03", "proj:one-offs/04"}
	waitRuns(t, h, want...)
	settled(t, h, want...)
}

// Large: a unit test cannot see judges taking slots before queued tickets in the real scheduler order.
func TestJudgeSchedule_JudgesStartBeforeQueuedTicketsOldestFirst(t *testing.T) {
	t.Parallel()
	const ticket = "proj:epic-a/01"
	// Queue order is the reverse of age, and the ticket is queued first.
	h, _, ctx := judgeHarness(t, []judgeFixture{
		{addr: ticket},
		{"proj:epic-b/01", "2026-01-02T00:00:00Z"},
		{"proj:one-offs/01", "2026-01-01T00:00:00Z"},
	}, nil, func(c *server.Config) { c.MaxAgents, c.MaxJudges = 1, 5 })
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	settled(t, h, judge1)

	changeSettings(h, func(s *server.Settings) { s.MaxAgents = 2 })
	waitRuns(t, h, "proj:epic-b/01", judge1)
	settled(t, h, "proj:epic-b/01", judge1)

	changeSettings(h, func(s *server.Settings) { s.MaxAgents = 3 })
	waitRuns(t, h, ticket, "proj:epic-b/01", judge1)
}

func TestJudgeSchedule_PausedQueueHoldsJudges(t *testing.T) {
	t.Parallel()
	h, _, ctx := judgeHarness(t, oneOffJudges("01"), map[string]string{"proj": `,"vcs":"none"`}, func(*server.Config) {})
	settled(t, h)
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
}

func TestJudgeSchedule_SoftBudgetHoldsJudges(t *testing.T) {
	t.Parallel()
	h, _, ctx := judgeHarness(t, oneOffJudges("01"), map[string]string{"proj": `,"vcs":"none"`}, func(c *server.Config) {
		c.BudgetSoftLimit = 5
	})
	h.Server.Budget().RecordSpend("spent", 6)
	resumeQueue(t, h, ctx)
	settled(t, h)

	soft := 100.0
	if res, err := h.Client.Admin.BudgetIncrease(ctx, wire.BudgetIncreaseRequest{Soft: &soft}); err != nil || res.Refused {
		t.Fatalf("increase: %+v, %v", res, err)
	}
	waitRuns(t, h, judge1)
}

// Large: a unit test cannot see a usage limit holding judges back and releasing them with the clock.
func TestJudgeSchedule_UsageLimitHoldsJudges(t *testing.T) {
	t.Parallel()
	h, fake, ctx := judgeHarness(t, oneOffJudges("01", "02"), map[string]string{"proj": `,"vcs":"none"`}, func(c *server.Config) {
		c.MaxJudges = 1
	})
	resumeQueue(t, h, ctx)
	const label = "one-offs-iter-01"
	servertest.WaitFor(t, 10*time.Second, "the first judge's prompt", func() bool { return len(fake.Prompts(label)) == 1 })
	fake.SetLimitedUnknownReset(label)
	fake.SetState(label, "done", "")
	servertest.WaitFor(t, 10*time.Second, "the hold shows", func() bool {
		ex, err := h.Client.Reads.Explain(ctx, judge1)
		return err == nil && ex.Verdict == wire.VerdictRateLimited
	})
	changeSettings(h, func(s *server.Settings) { s.MaxJudges = 2 })
	settled(t, h, judge1)

	fake.SetRateLimit(label, time.Time{})
	// The hold's "continue" puts the agent back to work; its turn then ends.
	servertest.WaitFor(t, 10*time.Second, "the hold re-prompts the judge", func() bool {
		return slices.Contains(fake.Prompts(label), "continue")
	})
	fake.SetState(label, "done", "")
	waitRuns(t, h, judge1, judge2)
}
