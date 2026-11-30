package schedules_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/runs"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil/runnerfake"
)

// edit saves new set times to the rig's Schedule through a store stamped by clock.
func (r *rig) edit(t *testing.T, clock *rigs.SchedulesClock, times ...string) {
	t.Helper()
	st := schedrec.NewStore(r.h.TicketStore).WithClock(clock.Now)
	it, err := st.Get(r.key.Project, r.key.Slug)
	if err != nil {
		t.Fatal(err)
	}
	s := it.Schedule
	s.Times = times
	if _, err := st.Update(r.key.Project, r.key.Slug, s); err != nil {
		t.Fatal(err)
	}
}

func newYork(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// A time that passed while the Schedule had its old times never runs after an edit.
func TestSchedulerRules_EditNeverRunsATimeBeforeTheSave(t *testing.T) {
	t.Parallel()
	r := start(t, 2, "09:00")
	r.enable(t)
	if err := r.h.Stop(); err != nil {
		t.Fatal(err)
	}
	r.clock.Set(at(9, 30))
	r.edit(t, r.clock, "09:00", "20:00")
	r.h.Restart(t)

	settle()
	r.waitRuns(t, 0)
	r.clock.Set(at(20, 0).Add(30 * time.Second))
	got := r.waitRuns(t, 1)
	if !got[0].ScheduledFor.Equal(at(20, 0)) {
		t.Errorf("scheduled_for = %v, want the new 20:00", got[0].ScheduledFor)
	}
}

// A second machine that slept through the edit moves its baseline to the save too.
func TestSchedulerRules_EditReachesAMachineThatSleptThroughIt(t *testing.T) {
	t.Parallel()
	r := start(t, 2, "09:00")
	r.enable(t)
	asleepClock := rigs.NewSchedulesClock(at(8, 0))
	asleep := servertest.StartWithStore(t, r.h.TicketStore, rigs.WithSchedulesClock(asleepClock))
	if err := asleep.Server.Schedules().Enable(r.key, asleepClock.Now()); err != nil {
		t.Fatal(err)
	}
	settle()
	if err := asleep.Stop(); err != nil {
		t.Fatal(err)
	}
	asleepClock.Set(at(9, 30))
	r.edit(t, asleepClock, "09:00", "20:00")
	asleep.Restart(t)

	settle()
	r.waitRuns(t, 0)
}

func TestSchedulerRules_TwoMachinesEachRunWithTheirOwnKey(t *testing.T) {
	t.Parallel()
	r := start(t, 2, "09:00")
	other := servertest.StartWithStore(t, r.h.TicketStore, rigs.WithSchedulesClock(r.clock))
	r.enable(t)
	if err := other.Server.Schedules().Enable(r.key, r.clock.Now()); err != nil {
		t.Fatal(err)
	}
	a, b := r.h.Server.Schedules().MachineID(), other.Server.Schedules().MachineID()
	if a == b {
		t.Fatalf("both machines have id %q", a)
	}
	settle()
	r.clock.Set(at(9, 0).Add(30 * time.Second))

	got := r.waitRuns(t, 2)
	settle()
	got = r.waitRuns(t, 2)
	have := map[string]bool{}
	for _, run := range got {
		have[run.Unique] = true
	}
	for _, id := range []string{a, b} {
		if want := "schedule:" + r.key.String() + "@" + id; !have[want] {
			t.Errorf("no run with unique %q, have %v", want, have)
		}
	}
}

func TestSchedulerRules_SpringForwardGapStartsAtTheFirstValidMoment(t *testing.T) {
	t.Parallel()
	ny := newYork(t)
	clock := rigs.NewSchedulesClock(time.Date(2027, 3, 14, 1, 0, 0, 0, ny))
	r := startOn(t, clock, 2, "02:30")
	r.enable(t)

	clock.Set(time.Date(2027, 3, 14, 1, 59, 0, 0, ny))
	settle()
	r.waitRuns(t, 0)
	clock.Set(time.Date(2027, 3, 14, 3, 0, 30, 0, ny))
	got := r.waitRuns(t, 1)
	if want := time.Date(2027, 3, 14, 3, 0, 0, 0, ny); !got[0].ScheduledFor.Equal(want) {
		t.Errorf("scheduled_for = %v, want %v", got[0].ScheduledFor, want)
	}
}

func TestSchedulerRules_FallBackRepeatStartsOneRun(t *testing.T) {
	t.Parallel()
	ny := newYork(t)
	clock := rigs.NewSchedulesClock(time.Date(2027, 11, 7, 0, 30, 0, 0, ny))
	r := startOn(t, clock, 3, "01:30")
	r.enable(t)

	first := time.Date(2027, 11, 7, 1, 30, 30, 0, ny)
	clock.Set(first)
	r.waitRuns(t, 1)
	clock.Set(first.Add(time.Hour))
	settle()
	r.waitRuns(t, 1)
}

// flakySubmitter fails every submit while failing is set.
type flakySubmitter struct {
	failing          bool
	attempts, queued []time.Time // queued: the attempts that succeeded
}

func (f *flakySubmitter) SubmitScheduled(_ wire.OneOffRequest, scheduledFor time.Time) (wire.OneOffResult, error) {
	f.attempts = append(f.attempts, scheduledFor)
	if f.failing {
		return wire.OneOffResult{}, errors.New("disk full")
	}
	f.queued = append(f.queued, scheduledFor)
	return wire.OneOffResult{}, nil
}

// bareRig is a Scheduler without a server: one 09:00 Schedule, switched on at
// 08:00, with a Late limit of 2 hours.
type bareRig struct {
	sc       *schedules.Scheduler
	sub      *flakySubmitter
	key      schedules.Key
	stateDir string
	now      time.Time
	notices  []string
}

func newBareRig(t *testing.T) *bareRig {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	s, err := schedrec.NewStore(store).WithClock(func() time.Time { return at(8, 0) }).Create("proj", schedrec.Schedule{
		Name: "Nightly", Prompt: "check the logs", Days: allDays(), Times: []string{"09:00"}, LateLimitHours: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	r := &bareRig{sub: &flakySubmitter{failing: true}, key: schedules.Key{Project: s.Project, Slug: s.Slug}, stateDir: t.TempDir()}
	r.sc = &schedules.Scheduler{
		Store:       schedrec.NewStore(store),
		Submit:      r.sub,
		Notify:      func(text string) { r.notices = append(r.notices, text) },
		TicketStore: store,
		Log:         slog.New(slog.DiscardHandler),
		Now:         func() time.Time { return r.now },
	}
	r.reopen(t)
	if err := r.sc.State.Enable(r.key, at(8, 0)); err != nil {
		t.Fatal(err)
	}
	return r
}

// reopen reads the state from disk again, as a server restart does.
func (r *bareRig) reopen(t *testing.T) {
	t.Helper()
	st, err := schedules.Open(r.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	r.sc.State = st
}

func (r *bareRig) checkAt(now time.Time) {
	r.now = now
	r.sc.Check()
}

func TestSchedulerRules_FailedSubmitIsRetriedUntilItStartsOneRun(t *testing.T) {
	t.Parallel()
	r := newBareRig(t)

	r.checkAt(at(9, 0))
	r.checkAt(at(9, 1))
	r.sub.failing = false
	r.checkAt(at(9, 2))
	r.checkAt(at(11, 30))

	if len(r.sub.attempts) != 3 || len(r.sub.queued) != 1 || !r.sub.queued[0].Equal(at(9, 0)) {
		t.Errorf("attempts = %v, queued = %v; want 3 attempts and one run for 09:00", r.sub.attempts, r.sub.queued)
	}
	if skips := r.sc.State.Skips(r.key); len(skips) != 0 {
		t.Errorf("skips = %+v, want none", skips)
	}
	if len(r.notices) != 0 {
		t.Errorf("notices = %v, want none", r.notices)
	}
}

func TestSchedulerRules_FailedSubmitPastTheLateLimitIsLoggedOnceAsCouldNotStart(t *testing.T) {
	t.Parallel()
	for _, restart := range []bool{false, true} {
		t.Run(fmt.Sprintf("restart=%v", restart), func(t *testing.T) {
			t.Parallel()
			r := newBareRig(t)

			r.checkAt(at(9, 0))
			if restart {
				r.reopen(t)
			}
			r.checkAt(at(11, 0))
			r.checkAt(at(11, 1))

			skips := r.sc.State.Skips(r.key)
			if len(skips) != 1 || skips[0].Reason != schedules.ReasonCouldNotStart || !skips[0].SetTime.Equal(at(9, 0)) {
				t.Fatalf("skips = %+v, want one could-not-start for 09:00", skips)
			}
			if len(r.sub.attempts) != 1 {
				t.Errorf("attempts = %v, want none past the Late limit", r.sub.attempts)
			}
			if len(r.notices) != 0 {
				t.Errorf("notices = %v, want none", r.notices)
			}
			runs, err := schedules.LastRuns(r.sc.TicketStore, r.sc.State, r.key, 2)
			if err != nil || len(runs) != 1 || runs[0].ReasonText != "gx could not start the run." {
				t.Errorf("last runs = %+v, %v", runs, err)
			}
		})
	}
}

// A failure for one day says nothing about a later set time that was never tried.
func TestSchedulerRules_NewerDueTimeReplacesAFailedOne(t *testing.T) {
	t.Parallel()
	r := newBareRig(t)

	r.checkAt(at(9, 0))
	next := at(9, 0).AddDate(0, 0, 1)
	r.checkAt(next.Add(3 * time.Hour))

	skips := r.sc.State.Skips(r.key)
	if len(skips) != 1 || skips[0].Reason != schedules.ReasonLate || !skips[0].SetTime.Equal(next) {
		t.Errorf("skips = %+v, want only a late skip for the newer time", skips)
	}
}

// seedCapRig builds a store with a root ticket and n due Schedules, starts the
// cap rig over it and moves the clock past 09:00. The Schedules use claude.
func seedCapRig(t *testing.T, n int, fake *runnerfake.Runner, opts ...func(*server.Config)) (*servertest.Harness, *rigs.SchedulesClock) {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	clock := rigs.NewSchedulesClock(at(8, 0))
	all := append([]func(*server.Config){servertest.WithRunner(fake), rigs.WithSchedulesClock(clock)}, opts...)
	h := rigs.StartOneOffsHarness(t, store, all...)
	st := schedrec.NewStore(store).WithClock(clock.Now)
	for i := range n {
		s, err := st.Create("proj", schedrec.Schedule{
			Name: string(rune('A' + i)), Prompt: "check", Days: allDays(), Times: []string{"09:00"}, LateLimitHours: 2, Harness: "claude",
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := h.Server.Schedules().Enable(schedules.Key{Project: s.Project, Slug: s.Slug}, clock.Now()); err != nil {
			t.Fatal(err)
		}
	}
	settle()
	return h, clock
}

// A Scheduled run counts against the one-off cap, not the per-root cap.
func TestSchedulerRules_ScheduledRunsUseTheOneOffCapNotThePerRootCap(t *testing.T) {
	t.Parallel()
	fake := runnerfake.NewRunner()
	h, clock := seedCapRig(t, 2, fake)
	h.Server.Registry().PutRun("proj:epic-a", runs.Run{Address: "proj:epic-a/90", Runner: "pty"})

	clock.Set(at(9, 0).Add(30 * time.Second))
	rigs.WaitForAgentKinds(t, fake, "01", "02")
}

// With the usage gate closed a Scheduled run stays queued until the gate opens.
func TestSchedulerRules_UsageGateKeepsTheRunQueuedUntilItOpens(t *testing.T) {
	t.Parallel()
	fake := runnerfake.NewRunner()
	rec := nativerunner.UsageRecord{SeenAt: time.Now(), FiveHour: &nativerunner.UsageWindow{UsedPercentage: 99, ResetsAt: time.Now().Add(time.Hour).Unix()}}
	h, clock := seedCapRig(t, 1, fake, rigs.WithUsageSample(t, rec))

	clock.Set(at(9, 0).Add(30 * time.Second))
	servertest.WaitFor(t, 10*time.Second, "the run is queued", func() bool {
		q, err := h.Client.Queue.Items(context.Background())
		return err == nil && len(q) > 0
	})
	settle()
	if k := fake.Kind("one-offs-iter-01"); k != "" {
		t.Fatalf("run started as %q while the gate was closed", k)
	}
	if res, err := h.Client.Admin.UsageOverride(context.Background(), ""); err != nil || res.Refused {
		t.Fatalf("override: %+v, %v", res, err)
	}
	rigs.WaitForAgentKinds(t, fake, "01")
}
