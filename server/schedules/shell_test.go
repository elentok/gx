package schedules_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/elentok/gx/check"
	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
)

// shellRig is a Scheduler without a server: one 09:00 Shell Schedule with a
// Late limit of 2 hours, switched on at 08:00, a fake load and a fake runner.
type shellRig struct {
	sc   *schedules.Scheduler
	sub  *flakySubmitter
	key  schedules.Key
	now  time.Time
	load float64
	exit int
	reqs chan schedules.ShellRequest
}

func newShellRig(t *testing.T, action schedrec.Action) *shellRig {
	t.Helper()
	return newShellRigLate(t, action, 2)
}

// newShellRigLate is newShellRig with the Schedule's Late limit in hours.
func newShellRigLate(t *testing.T, action schedrec.Action, late float64) *shellRig {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "root", "")
	prompt := "make test"
	if action == schedrec.ActionDailyFullCheck {
		prompt = ""
	}
	s, err := schedrec.NewStore(store).WithClock(func() time.Time { return at(8, 0) }).Create("proj", schedrec.Schedule{
		Name: "Build", Prompt: prompt, Action: action, Days: allDays(), Times: []string{"09:00"}, LateLimitHours: late,
	})
	if err != nil {
		t.Fatal(err)
	}
	st, err := schedules.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &shellRig{sub: &flakySubmitter{}, key: schedules.Key{Project: s.Project, Slug: s.Slug}, reqs: make(chan schedules.ShellRequest, 4)}
	r.sc = &schedules.Scheduler{
		Store: schedrec.NewStore(store), State: st, Submit: r.sub, TicketStore: store, Log: slog.New(slog.DiscardHandler),
		Now:        func() time.Time { return r.now },
		Load:       func() float64 { return r.load },
		ProjectDir: func(string) (string, error) { return "/work/proj", nil },
		RunShell:   func(req schedules.ShellRequest) (int, error) { r.reqs <- req; return r.exit, nil },
	}
	if err := st.Enable(r.key, at(8, 0)); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *shellRig) checkAt(now time.Time) {
	r.now = now
	r.sc.Check()
}

func (r *shellRig) records() []schedules.ShellRun {
	return r.sc.State.ShellRuns().Recent(r.key, 10)
}

func (r *shellRig) waitStatus(t *testing.T, want schedules.RunStatus) schedules.ShellRun {
	t.Helper()
	var got schedules.ShellRun
	servertest.WaitFor(t, 10*time.Second, "shell run "+string(want), func() bool {
		recs := r.records()
		if len(recs) != 1 {
			return false
		}
		got = recs[0]
		return got.Status == want
	})
	return got
}

func lowLoad() float64  { return 0 }
func highLoad() float64 { return check.HighLoadPerCore * 1000 }

func TestShell_LowLoadStartsAtOnceAndPasses(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	r.load = lowLoad()

	r.checkAt(at(9, 0))
	req := <-r.reqs
	rec := r.waitStatus(t, schedules.RunPassed)

	if req.Dir != "/work/proj" || req.Command != "make test" || !slices.Equal(req.Env, os.Environ()) {
		t.Errorf("request = %+v, want the project root, the command and the server environment", req)
	}
	if rec.ExitCode == nil || *rec.ExitCode != 0 || !rec.SetTime.Equal(at(9, 0)) || rec.OutputPath != req.OutputPath {
		t.Errorf("record = %+v, want exit 0 for 09:00 linking the output", rec)
	}
	if len(r.sub.attempts) != 0 {
		t.Errorf("submits = %v, want none", r.sub.attempts)
	}
	r.checkAt(at(9, 1))
	if n := len(r.records()); n != 1 {
		t.Errorf("records = %d after the run, want 1", n)
	}
}

func TestShell_SkipExitCodeIsSkippedOnlyForADailyFullCheck(t *testing.T) {
	t.Parallel()
	const reason = "Trunk has not changed since the last green run (abc1234)."
	for _, tc := range []struct {
		action schedrec.Action
		want   schedules.RunStatus
		reason string
		text   string
	}{
		{schedrec.ActionDailyFullCheck, schedules.RunSkipped, schedules.ReasonTrunkUnchanged, reason},
		{schedrec.ActionShell, schedules.RunFailed, "", ""},
	} {
		t.Run(string(tc.action), func(t *testing.T) {
			t.Parallel()
			r := newShellRig(t, tc.action)
			r.exit = dailyrun.SkipExitCode
			run := r.sc.RunShell
			r.sc.RunShell = func(req schedules.ShellRequest) (int, error) {
				if err := os.MkdirAll(filepath.Dir(req.OutputPath), 0o700); err != nil {
					t.Error(err)
				}
				if err := os.WriteFile(req.OutputPath, []byte("setup\n"+reason+"\n"), 0o600); err != nil {
					t.Error(err)
				}
				return run(req)
			}
			r.checkAt(at(9, 0))
			rec := r.waitStatus(t, tc.want)
			if rec.Reason != tc.reason {
				t.Errorf("reason = %q, want %q", rec.Reason, tc.reason)
			}
			if rec.ReasonText != tc.text {
				t.Errorf("reason text = %q, want %q", rec.ReasonText, tc.text)
			}
			if tc.action == schedrec.ActionDailyFullCheck {
				req := <-r.reqs
				if want := "gx schedules daily-run --output '" + req.OutputPath + "' 'proj' '" + r.key.Slug + "'"; req.Command != want {
					t.Errorf("command = %q, want %q", req.Command, want)
				}
			}
		})
	}
}

func TestShell_ExitThreeFails(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	r.exit = 3

	r.checkAt(at(9, 0))
	rec := r.waitStatus(t, schedules.RunFailed)
	if rec.ExitCode == nil || *rec.ExitCode != 3 {
		t.Errorf("exit code = %v, want 3", rec.ExitCode)
	}
}

func TestShell_HighLoadWaitsOneRecordUntilLoadDrops(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	r.load = highLoad()

	for _, m := range []int{0, 1, 2, 3} {
		r.checkAt(at(9, m))
	}
	recs := r.records()
	if len(recs) != 1 || recs[0].Status != schedules.RunWaiting || recs[0].Load != r.load {
		t.Fatalf("records = %+v, want one Waiting record holding the load", recs)
	}
	select {
	case req := <-r.reqs:
		t.Fatalf("started under high load: %+v", req)
	default:
	}

	r.load = lowLoad()
	r.checkAt(at(9, 4))
	<-r.reqs
	r.waitStatus(t, schedules.RunPassed)
}

func TestShell_HighLoadToTheLateLimitSkipsTheDay(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionShell)
	r.load = highLoad()

	r.checkAt(at(9, 0))
	r.checkAt(at(10, 59))
	r.checkAt(at(11, 0))
	r.checkAt(at(11, 1))

	recs := r.records()
	if len(recs) != 1 || recs[0].Status != schedules.RunSkipped || recs[0].Reason != schedules.ReasonLoadStayedHigh {
		t.Errorf("records = %+v, want one Skipped record with reason load-stayed-high", recs)
	}
	skips := r.sc.State.Skips(r.key)
	if len(skips) != 1 || skips[0].Reason != "load-stayed-high" || !skips[0].SetTime.Equal(at(9, 0)) {
		t.Errorf("skips = %+v, want one load-stayed-high entry for 09:00", skips)
	}
	if len(r.reqs) != 0 || len(r.sub.attempts) != 0 {
		t.Error("something started")
	}
}

func TestShell_CleanupSchedulesAreNotStarted(t *testing.T) {
	t.Parallel()
	r := newShellRig(t, schedrec.ActionCleanup)

	r.checkAt(at(9, 0))
	r.checkAt(at(9, 1))

	if len(r.records()) != 0 || len(r.reqs) != 0 || len(r.sub.attempts) != 0 {
		t.Error("a Cleanup Schedule was started")
	}
}
