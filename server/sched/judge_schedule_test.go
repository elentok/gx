package sched_test

import (
	"context"
	"path/filepath"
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
	"github.com/elentok/gx/tickets/schema"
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

// Large: a live judge-limit edit could be ignored, or running judges could use up the one-off cap, which only the running scheduler's claim passes show.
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

// Large: a queued ticket could take a free slot ahead of an older judge, which only the real scheduler's claim order as slots open shows.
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

// Large: a second judge could start during a usage limit or stay held after it lifts, which needs the real run hold and claim loop working together.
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

// judgedFollowUp points the judge at addr to a follow-up of its own that carries
// mark, and returns the follow-up's file.
func judgedFollowUp(t *testing.T, h *servertest.Harness, addr string, mark schema.UrgentMark) string {
	t.Helper()
	judge, err := tickets.ParseAddress(addr, tickets.AddressContext{})
	if err != nil {
		t.Fatal(err)
	}
	followUp := tickets.Address{Project: judge.Project, Epic: tickets.FollowUpsEpic, ID: judge.ID}
	servertest.WriteTicket(t, h.TicketStore, followUp.Project, followUp.Epic, followUp.ID, "f"+followUp.ID, "")
	path := filepath.Join(h.TicketStore, followUp.Project, followUp.Epic, "issues", followUp.ID+"-f"+followUp.ID+".md")
	setMark(t, path, mark)
	// A follow-up without a current judge would get one of its own.
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.CurrentJudge = addr }); err != nil {
		t.Fatal(err)
	}
	if err := judges.New(judges.Deps{StateDir: h.StateDir}).Create(judge, followUp, ""); err != nil {
		t.Fatal(err)
	}
	h.Server.Rescan()
	return path
}

func setMark(t *testing.T, path string, mark schema.UrgentMark) {
	t.Helper()
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.UrgentMark = mark }); err != nil {
		t.Fatal(err)
	}
}

func judgeCap(judgeLimit int) func(*server.Config) {
	return func(c *server.Config) { c.MaxAgents, c.MaxJudges = 10, judgeLimit }
}

func raiseJudgeCap(h *servertest.Harness, n int) {
	changeSettings(h, func(s *server.Settings) { s.MaxJudges = n })
}

var noVCS = map[string]string{"proj": `,"vcs":"none"`, "other": `,"vcs":"none"`}

// Large: a newer or non-urgent judge of one project could jump the line under the cap, which only real claim passes over several projects show.
func TestJudgeSchedule_UrgentFirstAcrossProjectsOldestFirstInEachClass(t *testing.T) {
	t.Parallel()
	const newerUrgent = "other:one-offs/03"
	const olderUrgent = "proj:one-offs/04"
	h, _, ctx := judgeHarness(t, []judgeFixture{
		{judge1, "2026-01-01T00:00:00Z"},
		{judge2, "2026-01-02T00:00:00Z"},
		{olderUrgent, "2026-01-03T00:00:00Z"},
		{newerUrgent, "2026-01-04T00:00:00Z"},
	}, noVCS, judgeCap(1))
	judgedFollowUp(t, h, olderUrgent, schema.PersonUrgentMark())
	judgedFollowUp(t, h, newerUrgent, schema.AgentUrgentMark("the build is red"))

	resumeQueue(t, h, ctx)
	waitRuns(t, h, olderUrgent)
	settled(t, h, olderUrgent)
	raiseJudgeCap(h, 2)
	waitRuns(t, h, newerUrgent, olderUrgent)
	settled(t, h, newerUrgent, olderUrgent)
	raiseJudgeCap(h, 3)
	waitRuns(t, h, newerUrgent, judge1, olderUrgent)
	settled(t, h, newerUrgent, judge1, olderUrgent)
}

func TestJudgeSchedule_AJudgeWithoutAnUrgentFollowUpCountsAsNormal(t *testing.T) {
	t.Parallel()
	const urgent = "proj:one-offs/04"
	// judge1's record names a follow-up that does not exist.
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03", "04"), noVCS, judgeCap(1))
	judgedFollowUp(t, h, judge2, schema.UrgentMark{})
	judgedFollowUp(t, h, judge3, schema.PersonOffMark())
	judgedFollowUp(t, h, urgent, schema.PersonUrgentMark())

	resumeQueue(t, h, ctx)
	waitRuns(t, h, urgent)
	raiseJudgeCap(h, 2)
	waitRuns(t, h, judge1, urgent)
	settled(t, h, judge1, urgent)
	raiseJudgeCap(h, 3)
	waitRuns(t, h, judge1, judge2, urgent)
	settled(t, h, judge1, judge2, urgent)
}

// Large: the scheduler could keep a held judge's old urgent mark and claim the wrong one next, which needs mark edits between real claim passes.
func TestJudgeSchedule_UrgentMarkOfAHeldJudgeAppliesAtTheNextClaim(t *testing.T) {
	t.Parallel()
	const judge4 = "proj:one-offs/04"
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03", "04"), noVCS, judgeCap(1))
	second := judgedFollowUp(t, h, judge2, schema.PersonUrgentMark())
	third := judgedFollowUp(t, h, judge3, schema.UrgentMark{})

	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge2)
	setMark(t, third, schema.PersonUrgentMark())
	// The running judge is not stopped for a newer urgent one.
	settled(t, h, judge2)
	raiseJudgeCap(h, 2)
	waitRuns(t, h, judge2, judge3)
	settled(t, h, judge2, judge3)

	fourth := judgedFollowUp(t, h, judge4, schema.PersonUrgentMark())
	setMark(t, fourth, schema.PersonOffMark())
	setMark(t, second, schema.PersonOffMark())
	raiseJudgeCap(h, 3)
	waitRuns(t, h, judge1, judge2, judge3)
	settled(t, h, judge1, judge2, judge3)
}

func TestJudgeSchedule_ProjectCapHoldsAnUrgentJudgeAndNotTheNext(t *testing.T) {
	t.Parallel()
	const (
		capped1 = "capped:one-offs/01"
		capped2 = "capped:one-offs/02"
		capped4 = "capped:one-offs/04"
	)
	h, _, ctx := judgeHarness(t, []judgeFixture{
		{capped1, "2026-01-01T00:00:00Z"},
		{capped2, "2026-01-02T00:00:00Z"},
		{capped4, "2026-01-03T00:00:00Z"},
		{judge3, "2026-01-04T00:00:00Z"},
	}, map[string]string{"capped": `,"vcs":"none","max-agents":1`, "proj": `,"vcs":"none"`}, judgeCap(10))
	judgedFollowUp(t, h, capped2, schema.PersonUrgentMark())
	judgedFollowUp(t, h, capped4, schema.PersonUrgentMark())

	resumeQueue(t, h, ctx)
	waitRuns(t, h, capped2, judge3)
	settled(t, h, capped2, judge3)
}

func TestJudgePace_HoldsAnUrgentJudge(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02", "03"), noVCS, paceConfig(clock, 1))
	judgedFollowUp(t, h, judge2, schema.PersonUrgentMark())
	judgedFollowUp(t, h, judge3, schema.PersonUrgentMark())

	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge2)
	wantPaced(t, h, ctx, judge3, paceStart.Add(time.Hour))
	settled(t, h, judge2)
}

// Large: an urgent judge queued late could wait behind an older one, which needs a running scheduler that already holds a waiting judge.
func TestJudgeSchedule_ALaterJudgeOfAnUrgentFollowUpStartsFirst(t *testing.T) {
	t.Parallel()
	const later = "proj:one-offs/03"
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02"), noVCS, judgeCap(1))
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)

	servertest.WriteTicketWith(t, h.TicketStore, "proj", tickets.OneOffsEpic, "03", "t03",
		servertest.TicketOpts{Type: "judge", CreatedAt: "2026-01-03T00:00:00Z"})
	judgedFollowUp(t, h, later, schema.PersonUrgentMark())
	queueRoots(t, h, ctx, later)
	raiseJudgeCap(h, 2)
	waitRuns(t, h, judge1, later)
	settled(t, h, judge1, later)
}
