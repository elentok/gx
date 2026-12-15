package schedules_test

import (
	"context"
	"testing"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/schedules"
)

func TestShell_RunsNeverReachTheOneOffListOrTheQueue(t *testing.T) {
	t.Parallel()
	r := start(t, 2, "09:00")
	runs := r.h.Server.Schedules().ShellRuns()
	for i, status := range []schedules.RunStatus{schedules.RunWaiting, schedules.RunRunning, schedules.RunPassed, schedules.RunFailed} {
		if _, err := runs.Create(schedules.ShellRun{Key: r.key, SetTime: at(9, i), Status: status}); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.runs(t); len(got) != 0 {
		t.Errorf("One-off list holds %d tickets, want none for shell runs: %+v", len(got), got)
	}
	q, err := r.h.Client.Queue.Items(context.Background())
	if err != nil || len(q) != 0 {
		t.Errorf("Queue = %+v (err %v), want empty", q, err)
	}
}

func TestShell_RunSubmitsNoOneOffTicket(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)

	r.checkAt(at(9, 0))
	<-r.reqs
	r.waitStatus(t, schedules.RunPassed)

	if len(r.sub.attempts) != 0 {
		t.Errorf("a shell run submitted %d One-off tickets, want none", len(r.sub.attempts))
	}
}
