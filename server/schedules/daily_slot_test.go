package schedules_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
)

// slotRig is a Scheduler without a server and with several Schedules. Each
// gated run blocks until the test lets it end.
type slotRig struct {
	t         *testing.T
	sc        *schedules.Scheduler
	store     string
	stateDir  string
	now       time.Time
	load      float64
	gate      chan struct{}
	started   chan string
	unchanged map[string]bool
	keys      map[string]schedules.Key
}

type slotSchedule struct {
	project, name string
	action        schedrec.Action
}

func newSlotRig(t *testing.T, late float64, specs ...slotSchedule) *slotRig {
	t.Helper()
	store := t.TempDir()
	r := &slotRig{
		t: t, store: store, stateDir: t.TempDir(), gate: make(chan struct{}, 8), started: make(chan string, 8),
		unchanged: map[string]bool{}, keys: map[string]schedules.Key{},
	}
	made := map[string]bool{}
	for _, sp := range specs {
		if !made[sp.project] {
			servertest.WriteTicket(t, store, sp.project, "epic-a", "01", "root", "")
			made[sp.project] = true
		}
		prompt := ""
		if sp.action == schedrec.ActionShell {
			prompt = "make test"
		}
		s, err := schedrec.NewStore(store).WithClock(func() time.Time { return at(8, 0) }).Create(sp.project, schedrec.Schedule{
			Name: sp.name, Prompt: prompt, Action: sp.action, Days: allDays(), Times: []string{"09:00"}, LateLimitHours: late,
		})
		if err != nil {
			t.Fatal(err)
		}
		r.keys[sp.name] = schedules.Key{Project: s.Project, Slug: s.Slug}
	}
	st, err := schedules.Open(r.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	r.sc = &schedules.Scheduler{
		Store: schedrec.NewStore(store), State: st, Submit: &flakySubmitter{}, TicketStore: store, Log: slog.New(slog.DiscardHandler),
		Now:            func() time.Time { return r.now },
		Load:           func() float64 { return r.load },
		ProjectDir:     func(string) (string, error) { return "/work", nil },
		TrunkUnchanged: func(_ string, k schedules.Key) bool { return r.unchanged[k.Slug] },
		RunShell: func(req schedules.ShellRequest) (int, error) {
			r.started <- req.Command
			for slug := range r.unchanged {
				if strings.HasSuffix(req.Command, "'"+slug+"'") {
					return dailyrun.SkipExitCode, nil
				}
			}
			<-r.gate
			return 0, nil
		},
	}
	return r
}

func (r *slotRig) enable(names ...string) {
	r.t.Helper()
	for _, n := range names {
		if err := r.sc.State.Enable(r.keys[n], at(8, 0)); err != nil {
			r.t.Fatal(err)
		}
	}
}

func (r *slotRig) checkAt(now time.Time) {
	r.now = now
	r.sc.Check()
}

// green stores a last green time for the Schedule, as the verb would.
func (r *slotRig) green(name string, when time.Time) {
	r.t.Helper()
	k := r.keys[name]
	if err := dailyrun.WriteRecord(r.stateDir, k.Project, k.Slug, dailyrun.Record{LastGreenAt: when, LastGreenCommit: "abc"}); err != nil {
		r.t.Fatal(err)
	}
}

func (r *slotRig) running() int {
	n := 0
	for _, run := range r.sc.State.ShellRuns().Active() {
		if run.Status == schedules.RunRunning {
			n++
		}
	}
	return n
}

// startedSlug waits for the next started run and returns its Schedule slug.
func (r *slotRig) startedSlug() string {
	r.t.Helper()
	select {
	case c := <-r.started:
		f := strings.Fields(c)
		return strings.Trim(f[len(f)-1], "'")
	case <-time.After(10 * time.Second):
		r.t.Fatal("no run started")
		return ""
	}
}

// finish ends the one gated run and waits until its record is final.
func (r *slotRig) finish() {
	r.t.Helper()
	r.gate <- struct{}{}
	servertest.WaitFor(r.t, 10*time.Second, "the run to end", func() bool { return r.running() == 0 })
}

func (r *slotRig) status(name string) schedules.RunStatus {
	recs := r.sc.State.ShellRuns().Recent(r.keys[name], 1)
	if len(recs) == 0 {
		return ""
	}
	return recs[0].Status
}

func daily(project, name string) slotSchedule {
	return slotSchedule{project, name, schedrec.ActionDailyFullCheck}
}

func TestDailySlot_TwoSchedulesNeverRunTogether(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		specs []slotSchedule
	}{
		{"two projects", []slotSchedule{daily("one", "Alpha"), daily("two", "Bravo")}},
		{"one project", []slotSchedule{daily("one", "Alpha"), daily("one", "Bravo")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newSlotRig(t, 2, tc.specs...)
			r.enable("Alpha", "Bravo")

			r.checkAt(at(9, 0))
			first := r.startedSlug()
			r.checkAt(at(9, 1))
			if n := r.running(); n != 1 {
				t.Fatalf("running = %d with both due, want 1", n)
			}
			r.finish()
			r.checkAt(at(9, 2))
			if second := r.startedSlug(); second == first {
				t.Errorf("second run = %q, want the other Schedule", second)
			}
			r.finish()
		})
	}
}

func TestDailySlot_OrderIsLongestWithoutGreenThenSlug(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 24, daily("one", "Delta"), daily("one", "Alpha"), daily("one", "Bravo"), daily("one", "Charlie"))
	r.enable("Delta", "Alpha", "Bravo", "Charlie")
	r.green("Alpha", at(0, 0).Add(-24*time.Hour))
	r.green("Charlie", at(0, 0).Add(-48*time.Hour))
	// Bravo and Delta never ran green: slug breaks the tie.

	var got []string
	for i := range 4 {
		r.checkAt(at(9, i))
		got = append(got, r.startedSlug())
		r.finish()
	}
	if want := "bravo delta charlie alpha"; strings.Join(got, " ") != want {
		t.Errorf("order = %v, want %s", got, want)
	}
}

func TestDailySlot_LateLimitCountsFromTheFreeSlot(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 1, daily("one", "Alpha"), daily("two", "Bravo"))
	r.enable("Alpha", "Bravo")

	r.checkAt(at(9, 0))
	r.startedSlug() // Alpha holds the slot for 3 hours.
	r.checkAt(at(10, 30))
	r.checkAt(at(12, 0))
	r.finish()
	r.checkAt(at(12, 0))
	if got := r.startedSlug(); got != r.keys["Bravo"].Slug {
		t.Errorf("run = %q, want Bravo after its 3 h wait", got)
	}
	if skips := r.sc.State.Skips(r.keys["Bravo"]); len(skips) != 0 {
		t.Errorf("skips = %+v, want none", skips)
	}
	r.finish()
}

func TestDailySlot_HighLoadForTheLateLimitFromTheFreeSlotSkips(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 1, daily("one", "Alpha"), daily("two", "Bravo"))
	r.enable("Alpha", "Bravo")

	r.checkAt(at(9, 0))
	r.startedSlug()
	r.checkAt(at(12, 0))
	r.finish()
	r.load = highLoad()
	r.checkAt(at(12, 0)) // the slot is free for Bravo from here
	r.checkAt(at(12, 59))
	if got := r.status("Bravo"); got != schedules.RunWaiting {
		t.Fatalf("status = %q before the limit, want waiting", got)
	}
	r.checkAt(at(13, 0))
	if got := r.status("Bravo"); got != schedules.RunSkipped {
		t.Errorf("status = %q after the limit, want skipped", got)
	}
	if skips := r.sc.State.Skips(r.keys["Bravo"]); len(skips) != 1 || skips[0].Reason != schedules.ReasonLoadStayedHigh {
		t.Errorf("skips = %+v, want one load-stayed-high skip", skips)
	}
}

func TestDailySlot_UnchangedTrunkTakesNoSlot(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 2, daily("one", "Alpha"), daily("two", "Bravo"))
	r.enable("Alpha", "Bravo")
	r.unchanged[r.keys["Alpha"].Slug] = true

	r.checkAt(at(9, 0))
	first, second := r.startedSlug(), r.startedSlug()
	// The runs report from their own goroutines, so the order is not asserted.
	if got, want := first+" "+second, r.keys["Alpha"].Slug+" "+r.keys["Bravo"].Slug; got != want && first+" "+second != r.keys["Bravo"].Slug+" "+r.keys["Alpha"].Slug {
		t.Errorf("started %q, want Alpha and Bravo in the same check", got)
	}
	r.finish()
}

func TestDailySlot_ShellRunDoesNotHoldTheSlot(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 2, slotSchedule{"one", "Shelly", schedrec.ActionShell}, daily("two", "Alpha"))
	r.enable("Shelly", "Alpha")

	r.checkAt(at(9, 0))
	r.startedSlug()
	r.startedSlug()
	if n := r.running(); n != 2 {
		t.Errorf("running = %d, want the Shell run and the Daily run together", n)
	}
	r.gate <- struct{}{}
	r.finish()
}

func TestDailySlot_SwitchOffStartsNothing(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 2, daily("one", "Alpha"))

	r.checkAt(at(9, 0))
	if recs := r.sc.State.ShellRuns().Recent(r.keys["Alpha"], 10); len(recs) != 0 {
		t.Errorf("records = %+v, want none with the switch off", recs)
	}
}

func TestDailySlot_WaitingRowNamesTheProjectAndTheScheduleWhenSeveral(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 2, daily("one", "Alpha"), daily("two", "Solo"), daily("one", "Bravo"))
	r.enable("Alpha", "Solo", "Bravo")

	r.checkAt(at(9, 0))
	r.startedSlug() // Alpha, with no green run, takes the slot
	r.checkAt(at(9, 1))
	for name, want := range map[string]string{
		"Bravo": "waiting for one's daily run (Bravo); Waiting for load below",
		"Solo":  "waiting for two's daily run; Waiting for load below",
	} {
		rows, err := schedules.LastRuns(r.store, r.sc.State, r.keys[name], 2)
		if err != nil || len(rows) != 1 || !strings.HasPrefix(rows[0].ReasonText, want) {
			t.Errorf("%s rows = %+v, %v; want text starting %q", name, rows, err, want)
		}
	}
	r.finish()
}

func TestDailySlot_FreeAfterTheRestartSweep(t *testing.T) {
	t.Parallel()
	r := newSlotRig(t, 2, daily("one", "Alpha"), daily("two", "Bravo"))
	r.enable("Bravo")
	// Alpha was running when the server died: its record is still active.
	if _, err := r.sc.State.ShellRuns().Create(schedules.ShellRun{Key: r.keys["Alpha"], SetTime: at(9, 0), Status: schedules.RunRunning}); err != nil {
		t.Fatal(err)
	}
	if err := r.sc.State.ShellRuns().InterruptActive(at(8, 30)); err != nil {
		t.Fatal(err)
	}
	if n := len(r.sc.State.ShellRuns().Active()); n != 0 {
		t.Fatalf("%d active records after the sweep, want none", n)
	}
	r.checkAt(at(9, 0))
	if got := r.startedSlug(); got != r.keys["Bravo"].Slug {
		t.Errorf("started %q, want Bravo to take the free slot", got)
	}
	r.finish()
}
