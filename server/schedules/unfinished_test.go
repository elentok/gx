package schedules_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
)

// testHealthTickets lists the tickets of the project's test-health epic.
func testHealthTickets(t *testing.T, store string) []tickets.Ticket {
	t.Helper()
	epics, err := tickets.Load(filepath.Join(store, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range epics {
		if e.Name == "test-health" {
			return e.Tickets
		}
	}
	return nil
}

// plantTree makes a leftover worktree directory of the Daily run.
func plantTree(t *testing.T, stateDir string, k schedules.Key) string {
	t.Helper()
	tree := filepath.Join(stateDir, "schedules", "daily-tree", k.Project+"--"+k.Slug)
	if err := os.MkdirAll(tree, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return tree
}

func timeOut(t *testing.T, r *shellRig) {
	t.Helper()
	started := r.blockUntilKilled()
	r.checkAt(at(9, 0))
	<-started
	r.checkAt(at(9, 0).Add(6 * time.Hour))
	r.waitStatus(t, schedules.RunFailed)
}

func TestDailyRun_TimeoutKillsTheChildRemovesTheTreeAndFilesOneTicket(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionDailyFullCheck)
	tree := plantTree(t, r.sc.State.Dir(), r.key)
	if err := dailyrun.WriteRecord(r.sc.State.Dir(), r.key.Project, r.key.Slug, dailyrun.Record{
		LastGreenCommit: "abc", LastGreenAt: at(9, 0).Add(-48 * time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	if err := epicstamp.StampEpicMerged(filepath.Join(r.sc.TicketStore, "proj", "epic-a"), at(9, 0).Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	timeOut(t, r)

	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("worktree stat err = %v, want it removed", err)
	}
	got := testHealthTickets(t, r.sc.TicketStore)
	if len(got) != 1 {
		t.Fatalf("test-health has %d tickets, want 1", len(got))
	}
	for _, want := range []string{"timed out", dailyrun.UnfinishedKey(r.key.Slug, dailyrun.TimedOut), "`epic-a`", "No tests are listed"} {
		if !strings.Contains(got[0].Title+got[0].Body, want) {
			t.Errorf("ticket lacks %q:\n%s", want, got[0].Body)
		}
	}
}

func TestDailyRun_FirstRunWithNoGreenCommitListsNoEpics(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionDailyFullCheck)
	if err := epicstamp.StampEpicMerged(filepath.Join(r.sc.TicketStore, "proj", "epic-a"), at(9, 0).Add(-24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	timeOut(t, r)

	got := testHealthTickets(t, r.sc.TicketStore)
	if len(got) != 1 || !strings.Contains(got[0].Body, "no earlier green run") || strings.Contains(got[0].Body, "`epic-a`") {
		t.Fatalf("tickets = %+v, want one saying no earlier green run and listing no epics", got)
	}
}

func TestDailyRun_ShellScheduleTimeoutFilesNothing(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	timeOut(t, r)
	if got := testHealthTickets(t, r.sc.TicketStore); len(got) != 0 {
		t.Errorf("test-health has %d tickets, want none", len(got))
	}
}

func TestDailyRun_RepeatTimeoutIsANoteAndInterruptionIsANewTicket(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionDailyFullCheck)
	timeOut(t, r)
	// A second run of the same Schedule: its record sits under another set time.
	started := r.blockUntilKilled()
	r.checkAt(at(9, 0).Add(24 * time.Hour))
	<-started
	r.checkAt(at(9, 0).Add(30 * time.Hour))
	servertest.WaitFor(t, 10*time.Second, "second timeout", func() bool {
		failed := 0
		for _, rec := range r.records() {
			if rec.Status == schedules.RunFailed {
				failed++
			}
		}
		return failed == 2
	})
	got := testHealthTickets(t, r.sc.TicketStore)
	if len(got) != 1 || !strings.Contains(got[0].Body, "again on") {
		t.Fatalf("tickets = %+v, want one ticket with a repeat note", got)
	}

	if _, err := r.sc.State.ShellRuns().Create(schedules.ShellRun{Key: r.key, SetTime: at(9, 5), Status: schedules.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := r.sc.Sweep(at(10, 0)); err != nil {
		t.Fatal(err)
	}
	if n := len(testHealthTickets(t, r.sc.TicketStore)); n != 2 {
		t.Errorf("test-health has %d tickets after an interruption, want 2", n)
	}
}

func TestDailyRun_RestartInterruptsTheRunAndFilesATicket(t *testing.T) {
	t.Parallel()
	r := start(t, 2, "09:00")
	if _, err := schedrec.NewStore(r.h.TicketStore).WithClock(r.clock.Now).Create("proj", schedrec.Schedule{
		Name: "Daily", Action: schedrec.ActionDailyFullCheck, Days: allDays(), Times: []string{"23:00"}, LateLimitHours: 2,
	}); err != nil {
		t.Fatal(err)
	}
	key := schedules.Key{Project: "proj", Slug: "daily"}
	if err := r.h.Stop(); err != nil {
		t.Fatal(err)
	}
	st, err := schedules.Open(r.h.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.ShellRuns().Create(schedules.ShellRun{Key: key, SetTime: at(23, 0), Status: schedules.RunRunning}); err != nil {
		t.Fatal(err)
	}
	tree := plantTree(t, r.h.StateDir, key)
	r.clock.Set(at(8, 30))
	r.h.Restart(t)

	got := testHealthTickets(t, r.h.TicketStore)
	if len(got) != 1 || !strings.Contains(got[0].Title+got[0].Body, "interrupted") || !strings.Contains(got[0].Body, "no earlier green run") {
		t.Fatalf("tickets = %+v, want one interrupted ticket", got)
	}
	if _, err := os.Stat(tree); !os.IsNotExist(err) {
		t.Errorf("worktree stat err = %v, want it removed", err)
	}
}
