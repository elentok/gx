package sched_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/judgepace"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sched"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/explainwait"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// fileFollowUp files follow-up id of proj, waiting on judge.
func fileFollowUp(t *testing.T, h *servertest.Harness, id, judge string) {
	t.Helper()
	servertest.WriteTicket(t, h.TicketStore, "proj", "follow-ups", id, "f"+id, "")
	path := filepath.Join(h.TicketStore, "proj", "follow-ups", "issues", id+"-f"+id+".md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.CurrentJudge = judge }); err != nil {
		t.Fatal(err)
	}
	h.Server.Rescan()
}

// waitingRows is the waiting follow-ups once the list has n of them.
func waitingRows(t *testing.T, h *servertest.Harness, ctx context.Context, n int) []followuplist.FollowUpRow {
	t.Helper()
	var got followuplist.FollowUpList
	var err error
	if !servertest.Poll(10*time.Second, func() bool {
		got, err = h.Client.Reads.FollowUps(ctx, followuplist.FollowUpQuery{})
		return err == nil && len(got.Waiting) == n
	}) {
		t.Fatalf("follow-ups = %+v, %v; want %d waiting", got, err, n)
	}
	return got.Waiting
}

func TestJudgePaceList_PacedRowsCarryTheExplainTimeUnderARateLimitToo(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, fake, ctx := judgeHarness(t, oneOffJudges("01", "02", "03"), map[string]string{"proj": `,"vcs":"none"`}, paceConfig(clock, 1))
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	fileFollowUp(t, h, "01", judge2)
	fileFollowUp(t, h, "02", judge3)
	next := paceStart.Add(time.Hour)
	wantPaced(t, h, ctx, judge2, next)

	check := func() {
		t.Helper()
		for _, row := range waitingRows(t, h, ctx, 2) {
			if row.PaceCause != followuplist.FollowUpPaceCauseHourlyLimit || !row.NextStart.Truncate(time.Second).Equal(next) {
				t.Errorf("row %s = %q until %s, want the hourly limit until %s", row.Address, row.PaceCause, row.NextStart, next)
			}
		}
	}
	check()

	const label = "one-offs-iter-01"
	fake.SetLimitedUnknownReset(label)
	fake.SetState(label, agentrunner.StateDone, "")
	explainwait.For(t, h, judge2, wire.VerdictRateLimited, func(v string) bool { return v == wire.VerdictRateLimited })
	check()
}

func TestJudgePaceList_ASkippingJudgeHasNoPaceFields(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01", "02"), map[string]string{"proj": `,"vcs":"none"`}, func(c *server.Config) {
		paceConfig(clock, 1)(c)
		c.MaxJudges = 1
	})
	path := filepath.Join(h.TicketStore, "proj", "one-offs", "issues", "02-t02.md")
	if err := schema.UpdateTicket(path, func(tk *schema.Ticket) { tk.SkipJudgePace = true }); err != nil {
		t.Fatal(err)
	}
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	fileFollowUp(t, h, "01", judge2)

	row := waitingRows(t, h, ctx, 1)[0]
	if row.PaceCause != "" || !row.NextStart.IsZero() {
		t.Errorf("row = %q until %s, want no pace fields", row.PaceCause, row.NextStart)
	}
}

// One pacer reads each run log once: a judge's earlier run that appears after
// the first read stays unseen by that pacer, and a new pacer sees it.
func TestJudgePaceList_OnePassReadsEachRunLogOnce(t *testing.T) {
	t.Parallel()
	h, _, _ := judgeHarness(t, oneOffJudges("01", "02"), map[string]string{"proj": `,"vcs":"none"`}, func(*server.Config) {})
	live := h.Server.Scheduler().Explain
	// The fixture queues the epic with claude, and a queue item's agent beats an earlier run.
	if _, err := live.Queue.RemoveRoot(queue.RootRef{Project: "proj", Epic: "one-offs"}); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var asked []agent.AgentKind
	usage := func(k agent.AgentKind) limits.NewestUsage {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, k)
		return limits.NewestUsage{}
	}
	x := sched.NewExplainer(sched.ExplainerDeps{
		Harness:  live.Harness,
		Settings: live.Settings,
		Pace:     judgepace.Open(t.TempDir(), live.Settings, usage, nil),
	})
	takeAsked := func() []agent.AgentKind {
		mu.Lock()
		defer mu.Unlock()
		out := asked
		asked = nil
		return out
	}
	judge := func(id string) (tickets.Address, tickets.Ticket) {
		return tickets.Address{Project: "proj", Epic: "one-offs", ID: id}, tickets.Ticket{Type: string(schema.TypeJudge)}
	}

	pacer := x.JudgePacer()
	pacer(judge("01"))
	if got := takeAsked(); !slices.Equal(got, []agent.AgentKind{agent.AgentClaude}) {
		t.Fatalf("first judge asked about %v, want claude", got)
	}

	addr2, _ := judge("02")
	cwd := t.TempDir()
	dir, err := live.Projects.Dir("proj")
	if err != nil {
		t.Fatal(err)
	}
	if err := runlog.AppendEvent(dir, "one-offs", runlog.Event{
		Type: string(events.IterationStarted), Ticket: "02", Agent: agent.AgentCodex, AgentSession: "c2", Cwd: cwd,
	}); err != nil {
		t.Fatal(err)
	}
	home, err := live.Projects.CodexHomeOf(addr2)
	if err != nil {
		t.Fatal(err)
	}
	rollout := filepath.Join(home, "sessions", "rollout-c2.jsonl")
	if err := os.MkdirAll(filepath.Dir(rollout), 0o755); err != nil {
		t.Fatal(err)
	}
	meta := fmt.Sprintf(`{"type":"session_meta","payload":{"id":"c2","cwd":%q}}`+"\n", cwd)
	if err := os.WriteFile(rollout, []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}

	pacer(judge("02"))
	if got := takeAsked(); len(got) != 0 {
		t.Errorf("same pacer asked about %v for the second judge, want nothing: it reuses its first read", got)
	}

	x.JudgePacer()(judge("02"))
	if got := takeAsked(); !slices.Equal(got, []agent.AgentKind{agent.AgentCodex}) {
		t.Errorf("new pacer asked about %v for the second judge, want codex", got)
	}
}

// Large: a settings edit or clock change could send clients no event or repeated ones, which only the running server's passes and event stream show.
func TestJudgePaceList_AnEventForEachChangeOfTheAnswer(t *testing.T) {
	t.Parallel()
	clock := servertest.NewRestClock(paceStart)
	h, _, ctx := judgeHarness(t, oneOffJudges("01"), map[string]string{"proj": `,"vcs":"none"`}, paceConfig(clock, 2))
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	resumeQueue(t, h, ctx)
	waitRuns(t, h, judge1)
	next := func(what string) {
		t.Helper()
		wait, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		t.Log("waiting for the event of " + what)
		servertest.WaitForEvent(wait, t, evs, followuplist.EventFollowUpPaceChanged, "")
	}

	changeSettings(h, func(s *server.Settings) { s.JudgeStartsPerHour = 1 })
	next("a hold that the lowered limit starts")

	// Passes with the same answer publish nothing. The marker bounds the read.
	explain := h.Server.Scheduler().Explain
	explain.PublishChanges()
	explain.PublishChanges()
	const marker = "test-marker"
	explain.Events.Publish(marker, "")
	for ev := range evs {
		if ev.Type == marker {
			break
		}
		if ev.Type == followuplist.EventFollowUpPaceChanged {
			t.Fatal("a second event for an unchanged answer")
		}
	}
	changeSettings(h, func(s *server.Settings) { s.JudgeStartsPerHour = 2 })
	next("a hold that the raised limit ends")

	changeSettings(h, func(s *server.Settings) { s.JudgeStartsPerHour = 1 })
	next("a second hold")
	clock.Advance(time.Hour + time.Second)
	next("a hold that the clock ends")
}
