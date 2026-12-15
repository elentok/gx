package schedules_test

import (
	"os"
	"slices"
	"testing"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
)

// blockUntilKilled makes the fake runner hold its run until its context ends,
// as a killed child does.
func (r *shellRig) blockUntilKilled() chan schedules.ShellRequest {
	started := make(chan schedules.ShellRequest, 4)
	r.sc.RunShell = func(req schedules.ShellRequest) (int, error) {
		started <- req
		<-req.Ctx.Done()
		return -1, nil
	}
	return started
}

func TestShellRun_PastTheLimitIsKilledAndFailed(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	started := r.blockUntilKilled()

	r.checkAt(at(9, 0))
	req := <-started
	r.checkAt(at(9, 0).Add(6*time.Hour - time.Second))
	if req.Ctx.Err() != nil {
		t.Fatal("killed one tick under the limit")
	}
	if rec := r.records()[0]; rec.Status != schedules.RunRunning {
		t.Fatalf("status = %q one tick under the limit, want running", rec.Status)
	}

	r.checkAt(at(9, 0).Add(6 * time.Hour))
	rec := r.waitStatus(t, schedules.RunFailed)
	if rec.Reason != schedules.ReasonRunLimit {
		t.Errorf("reason = %q, want %q", rec.Reason, schedules.ReasonRunLimit)
	}
}

func TestShellRun_WaitBeforeTheLocksDoesNotCount(t *testing.T) {
	t.Parallel()
	r := newShellRigLate(t, schedrec.ActionShell, 24)
	started := r.blockUntilKilled()
	r.load = highLoad()

	r.checkAt(at(9, 0))
	r.checkAt(at(16, 0)) // waited past the 6 hour run limit
	if rec := r.records()[0]; rec.Status != schedules.RunWaiting {
		t.Fatalf("status = %q after a long wait, want waiting", rec.Status)
	}
	r.load = lowLoad()
	r.checkAt(at(16, 1))
	<-started
	r.checkAt(at(16, 1).Add(time.Hour))
	if rec := r.records()[0]; rec.Status != schedules.RunRunning {
		t.Fatalf("status = %q, want running: the wait must not count", rec.Status)
	}
}

func TestShellRun_ScheduleSetsItsOwnLimit(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	s := schedrec.NewStore(store)
	created, err := s.Create("proj", schedrec.Schedule{
		Name: "Long", Prompt: "make", Action: schedrec.ActionShell, Days: allDays(), Times: []string{"09:00"}, RunLimitHours: 12,
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Get("proj", created.Slug)
	if err != nil {
		t.Fatal(err)
	}
	if got.RunLimitHours != 12 {
		t.Errorf("run limit = %v after a save and read, want 12", got.RunLimitHours)
	}
	other, err := s.Create("proj", schedrec.Schedule{
		Name: "Plain", Prompt: "make", Action: schedrec.ActionShell, Days: allDays(), Times: []string{"09:00"},
	})
	if err != nil || other.RunLimitHours != 0 {
		t.Errorf("run limit = %v (err %v), want unset so the 6 hour default applies", other.RunLimitHours, err)
	}
}

func TestShellRun_RestartSweepsActiveRecords(t *testing.T) {
	t.Parallel()
	r := start(t, 2, "09:00")
	r.enable(t)
	if err := r.h.Stop(); err != nil {
		t.Fatal(err)
	}
	st, err := schedules.Open(r.h.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	var ids [3]string
	for i, status := range []schedules.RunStatus{schedules.RunRunning, schedules.RunWaiting, schedules.RunPassed} {
		ids[i], err = st.ShellRuns().Create(schedules.ShellRun{Key: r.key, SetTime: at(9, i), Status: status})
		if err != nil {
			t.Fatal(err)
		}
	}
	r.clock.Set(at(8, 30))
	r.h.Restart(t)

	want := map[string]schedules.RunStatus{ids[0]: schedules.RunInterrupted, ids[1]: schedules.RunInterrupted, ids[2]: schedules.RunPassed}
	servertest.WaitFor(t, 5*time.Second, "records swept", func() bool {
		recs := r.h.Server.Schedules().ShellRuns().Recent(r.key, 10)
		return len(recs) == 3 && !slices.ContainsFunc(recs, func(x schedules.ShellRun) bool { return x.Status != want[x.ID] })
	})
	if n := len(r.h.Server.Schedules().ShellRuns().Active()); n != 0 {
		t.Errorf("%d active records after the sweep, want none", n)
	}
}

func TestShellRun_CommandRunsInTheProjectRootWithTheServerEnvironment(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	r.checkAt(at(9, 0))
	req := <-r.reqs
	if req.Dir != "/work/proj" || !slices.Equal(req.Env, os.Environ()) {
		t.Errorf("request = %+v, want the project root and the server environment", req)
	}
}
