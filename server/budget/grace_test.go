package budget_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/events"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/budget"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/runnerfake"
	"github.com/elentok/gx/tickets/schema"
)

type graceFixture struct {
	h          *servertest.Harness
	path       string
	store      string
	evs        <-chan wire.Event
	ctx        context.Context
	startTitle string
}

// Seam: the start banner title shows the configured grace duration.
func TestHardLimitGrace_StartTitleShowsGrace(t *testing.T) {
	t.Parallel()
	for grace, want := range map[time.Duration]string{
		60 * time.Second:       "gx: agents stop in 60s",
		90 * time.Second:       "gx: agents stop in 90s",
		600 * time.Millisecond: "gx: agents stop in 600ms",
	} {
		if got := budget.HardGraceTitle(grace); got != want {
			t.Errorf("title(%v) = %q, want %q", grace, got, want)
		}
	}
}

// startGraceServer runs epic-a's one ticket as a live agent with today's spend
// at $8 and a $20 hard limit, and leaves epic-b unqueued.
func startGraceServer(t *testing.T, grace time.Duration, opts ...func(*server.Config)) graceFixture {
	t.Helper()
	store, repo := t.TempDir(), testutil.TempRepo(t)
	servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
	servertest.WriteTicket(t, store, "proj", "epic-b", "01", "second", "")
	servertest.SetProjectRepo(t, store, "proj", repo)
	path := filepath.Join(t.TempDir(), "config.json")
	opts = append([]func(*server.Config){servertest.WithConfigFile(path), servertest.WithRunner(runnerfake.NewRunner()), func(c *server.Config) {
		c.BudgetHardLimit = 20
		c.BudgetKillGrace = 10 * time.Millisecond
		c.BudgetPollInterval = time.Hour
		c.HardLimitGrace = grace
	}}, opts...)
	h := servertest.StartWithStore(t, store, opts...)
	h.Server.Budget().RecordSpend("spent", 8)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	if _, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", "claude"); err != nil {
		t.Fatal(err)
	}
	waitRuns(ctx, t, h, 1)
	// A launching run has no session yet, so the stop would skip it and report
	// zero agents stopped.
	servertest.WaitFor(t, 10*time.Second, "no launching runs", func() bool { return h.Server.Budget().LaunchingRuns() == 0 })
	snap, err := h.Client.Snapshot(ctx)
	if err != nil {
		t.Fatal(err)
	}
	evs, err := h.Client.Events(ctx, snap.Seq)
	if err != nil {
		t.Fatal(err)
	}
	return graceFixture{h: h, path: path, store: store, evs: evs, ctx: ctx, startTitle: budget.HardGraceTitle(grace)}
}

// lowerBelowSpend reloads a $6 hard limit and checks the reports: the start
// banner plus one plain reload banner, not a second one for the grace period.
func (f graceFixture) lowerBelowSpend(t *testing.T) {
	t.Helper()
	servertest.WriteConfig(t, f.path, f.store, budgetLimits(0, 6))
	res := reload(t, f.h)
	if res.Refused || len(res.Warnings) != 0 || !slices.Contains(res.Changed, "budget.hard-limit") {
		t.Fatalf("reload = %+v, want budget.hard-limit changed with no warnings", res)
	}
	ev := servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
	want := f.startTitle + ": New hard budget limit ($6.00) is below today's spend ($8.00). 1 agents will stop. " +
		"Raise the limit in config.json or run `gx budget increase` to cancel."
	if ev.Level != wire.EventLevelWarning || ev.Message != want {
		t.Fatalf("start event = %+v, want warning %q", ev, want)
	}
	ev = servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
	if ev.Level != wire.EventLevelSuccess || !strings.HasPrefix(ev.Message, "gx config reloaded successfully") {
		t.Fatalf("reload event = %+v, want the success banner", ev)
	}
	if !f.hasBanner(f.startTitle) {
		t.Errorf("banners = %+v, want the start banner", f.h.Banners.Sent())
	}
}

// The grace banners are system banners: the Desktop switch hides them, the
// kind list does not, and the countdown runs either way.
// Large: the switch could hide the countdown too, which needs the live grace timer and the banner.
func TestHardLimitGrace_DesktopSwitchHidesTheBannerNotTheCountdown(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		desktop map[string]any
		banner  bool
	}{
		{"switch off", map[string]any{"enabled": false}, false},
		{"switch on with an empty list", map[string]any{"enabled": true, "kinds": []string{}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			f := startGraceServer(t, time.Hour)
			// The banner goes out on its own goroutine, so the switch is set by an
			// earlier reload than the one that starts the countdown.
			channels := map[string]any{"desktop": tc.desktop}
			servertest.WriteConfig(t, f.path, f.store, map[string]any{"notification-channels": channels})
			if res := reload(t, f.h); res.Refused {
				t.Fatalf("channels reload = %+v", res)
			}
			servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
			cfg := budgetLimits(0, 6)
			cfg["notification-channels"] = channels
			servertest.WriteConfig(t, f.path, f.store, cfg)
			if res := reload(t, f.h); res.Refused {
				t.Fatalf("reload = %+v", res)
			}
			servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
			servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
			st, err := f.h.Client.Admin.ConfigStatus(f.ctx)
			if err != nil {
				t.Fatal(err)
			}
			if left := time.Until(st.HardStopAt); left <= 0 || left > time.Hour {
				t.Errorf("hard stop at = %v, want the countdown running", st.HardStopAt)
			}
			if got := f.waitBanners(f.startTitle, 1) == 1; got != tc.banner {
				t.Errorf("start banner shown = %v, want %v", got, tc.banner)
			}
		})
	}
}

func TestHardLimitGrace_ConfigStatusShowsCountdown(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour)
	f.lowerBelowSpend(t)
	st, err := f.h.Client.Admin.ConfigStatus(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if left := time.Until(st.HardStopAt); left <= 0 || left > time.Hour {
		t.Errorf("hard stop at = %v, want within the next hour", st.HardStopAt)
	}
}

// hasBanner waits briefly for a banner titled title.
func (f graceFixture) hasBanner(title string) bool {
	return servertest.Poll(2*time.Second, func() bool { return f.countBanners(title) > 0 })
}

// waitBanners waits briefly for n banners titled title, and returns the count.
func (f graceFixture) waitBanners(title string, n int) int {
	servertest.Poll(2*time.Second, func() bool { return f.countBanners(title) >= n })
	return f.countBanners(title)
}

func (f graceFixture) countBanners(title string) int {
	n := 0
	for _, b := range f.h.Banners.Sent() {
		if b.Title == title {
			n++
		}
	}
	return n
}

func (f graceFixture) pauseKind(t *testing.T) string {
	t.Helper()
	tk, err := schema.ParseTicket(filepath.Join(f.store, "proj", "epic-a", "issues", "01-first.md"))
	if err != nil {
		t.Fatal(err)
	}
	return tk.PauseReason.LegacyKind()
}

// expectHeld checks the grace period's effect: nothing killed, no new start.
func (f graceFixture) expectHeld(t *testing.T) {
	t.Helper()
	if _, err := f.h.Client.Queue.Add(f.ctx, "proj:epic-b/01", "claude"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // negative wait: a launch would come within a few 50ms polls
	if runs := f.h.Server.Runs(); len(runs) != 1 {
		t.Fatalf("runs = %+v, want only the running agent during the grace period", runs)
	}
	st := f.h.Server.Budget().Status(time.Now())
	if st.HardLatched || !st.BudgetPaused || f.h.Server.Settings().HardStopAt().IsZero() {
		t.Errorf("status = %+v, want paused, unlatched, with a stop time", st)
	}
}

// expectCancelled checks a raise ended the grace period without a kill.
func (f graceFixture) expectCancelled(t *testing.T) {
	t.Helper()
	const title = "gx: agent stop cancelled — hard budget limit raised."
	if !f.hasBanner(title) {
		t.Fatalf("banners = %+v, want the cancel banner", f.h.Banners.Sent())
	}
	waitRuns(f.ctx, t, f.h, 2) // starts resume
	if st := f.h.Server.Budget().Status(time.Now()); st.BudgetPaused || !f.h.Server.Settings().HardStopAt().IsZero() {
		t.Errorf("status = %+v, want unpaused with no stop time", st)
	}
	if kind := f.pauseKind(t); kind != "" {
		t.Errorf("pause kind = %q, want the agent still running", kind)
	}
}

// Seam: when the grace period ends with spend still at the limit, the agents
// stop through the budget-kill path and the done banner reports how many.
// Large: expiry could leave agents running, which needs the live timer and real agents.
func TestHardLimitGrace_ExpiryStopsAgents(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, 600*time.Millisecond)
	f.lowerBelowSpend(t)
	if kind := f.pauseKind(t); kind != "" {
		t.Fatalf("pause kind = %q right after the reload, want no kill yet", kind)
	}
	f.expectHeld(t)

	const done = "gx: 1 agents stopped — hard budget limit reached."
	ev := servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
	for strings.HasPrefix(ev.Message, "gx config reloaded") {
		ev = servertest.WaitForEvent(f.ctx, t, f.evs, wire.EventConfigReloaded, "")
	}
	if ev.Level != wire.EventLevelError || ev.Message != done {
		t.Fatalf("done event = %+v, want error %q", ev, done)
	}
	if !f.hasBanner(done) {
		t.Errorf("banners = %+v, want the done banner", f.h.Banners.Sent())
	}
	if kind := f.pauseKind(t); kind != string(events.BudgetKilled) {
		t.Errorf("pause kind = %q, want budget-killed", kind)
	}
	if !f.h.Server.Budget().Status(time.Now()).HardLatched {
		t.Error("hard limit not latched after the grace period")
	}
}

// Seam: a reload raising the hard limit above spend cancels the countdown.
func TestHardLimitGrace_ReloadRaiseCancels(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour)
	f.lowerBelowSpend(t)
	f.expectHeld(t)

	servertest.WriteConfig(t, f.path, f.store, budgetLimits(0, 30))
	reload(t, f.h)
	f.expectCancelled(t)
}

// Seam: `gx budget increase` above spend cancels the countdown too.
func TestHardLimitGrace_BudgetIncreaseCancels(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour)
	f.lowerBelowSpend(t)
	f.expectHeld(t)

	hard := 30.0
	if res, err := f.h.Client.Admin.BudgetIncrease(f.ctx, wire.BudgetIncreaseRequest{Hard: &hard}); err != nil || res.Refused {
		t.Fatalf("increase = %+v, %v", res, err)
	}
	f.expectCancelled(t)
}

// Seam: `gx budget override` cancels the countdown, so a later lowering reload
// starts a fresh one instead of inheriting the old deadline.
func TestHardLimitGrace_OverrideCancels(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour)
	f.lowerBelowSpend(t)
	stopAt := f.h.Server.Settings().HardStopAt()
	f.expectHeld(t)

	if res, err := f.h.Client.Admin.BudgetOverride(f.ctx); err != nil || res.Refused {
		t.Fatalf("override = %+v, %v", res, err)
	}
	f.expectCancelled(t)
	if f.h.Server.Budget().HardGraceRunning() {
		t.Fatal("countdown still running after the override")
	}

	// Spend since the override stays under the $6 limit, so only the reload
	// lowering it to $5 reaches it.
	f.h.Server.Budget().RecordSpend("more", 5.5)
	servertest.WriteConfig(t, f.path, f.store, budgetLimits(0, 5))
	reload(t, f.h)
	if n := f.waitBanners(f.startTitle, 2); n != 2 {
		t.Errorf("start banners = %d, want a second one for the fresh countdown", n)
	}
	if got := f.h.Server.Settings().HardStopAt(); !got.After(stopAt) {
		t.Errorf("stop time = %v, want a fresh deadline after %v", got, stopAt)
	}
}

// Seam: grace expiry racing frequent budget polls sends no hard-limit chat
// notice, and stops the agents once.
// Large: a poll racing the expiry could send a chat notice, which needs the live timer and poll loop.
func TestHardLimitGrace_ExpiryDuringPollsSendsNoChatNotice(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var bodies []string
	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
	}))
	t.Cleanup(hook.Close)
	f := startGraceServer(t, 300*time.Millisecond, func(c *server.Config) {
		c.BudgetPollInterval = time.Millisecond
		c.Chat = notify.ServerChatConfig{SlackWebhookURL: hook.URL,
			GateStatePath: filepath.Join(t.TempDir(), "gate.json"), FlushInterval: 20 * time.Millisecond}
	})
	f.h.Server.Budget().SetCostOf(func(wire.IterationInfo) (float64, bool) { return 0, false })
	f.lowerBelowSpend(t)

	const done = "gx: 1 agents stopped — hard budget limit reached."
	if !f.hasBanner(done) { // waits out the countdown
		t.Fatalf("banners = %+v, want the done banner", f.h.Banners.Sent())
	}
	time.Sleep(100 * time.Millisecond) // negative wait: a chat batch (20ms flush) would flush by now
	if n := f.countBanners(done); n != 1 {
		t.Errorf("done banners = %d, want 1", n)
	}
	if kind := f.pauseKind(t); kind != string(events.BudgetKilled) {
		t.Errorf("pause kind = %q, want budget-killed", kind)
	}
	mu.Lock()
	defer mu.Unlock()
	for _, b := range bodies {
		if strings.Contains(b, "hard limit") {
			t.Errorf("chat got a hard-limit notice: %s", b)
		}
	}
}

// Seam: a watcher reload still in flight at shutdown cannot leave a countdown
// running after Serve returns.
func TestHardLimitGrace_ShutdownStopsCountdownAfterWatcher(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour, func(c *server.Config) {
		c.WatchConfig = true
		c.ConfigWatchDebounce = 10 * time.Millisecond
	})
	unlock := f.h.Server.Settings().LockReload()
	servertest.WriteConfig(t, f.path, f.store, budgetLimits(0, 6))
	time.Sleep(200 * time.Millisecond) // negative wait: the watcher's reload now waits on the lock; no event marks that
	stopped := make(chan error, 1)
	go func() { stopped <- f.h.Stop() }()
	time.Sleep(200 * time.Millisecond) // negative wait: shutdown now waits on the watcher; no event marks that
	unlock()
	if err := <-stopped; err != nil {
		t.Fatal(err)
	}
	if f.h.Server.Budget().HardGraceRunning() {
		t.Error("countdown still running after shutdown")
	}
}

// Seam: a second lowering reload during the countdown neither restarts it nor
// announces it again.
func TestHardLimitGrace_SecondLoweringKeepsOneTimer(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour)
	f.lowerBelowSpend(t)
	stopAt := f.h.Server.Settings().HardStopAt()

	servertest.WriteConfig(t, f.path, f.store, budgetLimits(0, 5))
	reload(t, f.h)
	time.Sleep(100 * time.Millisecond) // negative wait: a second start banner would show by now
	if n := f.countBanners(f.startTitle); n != 1 {
		t.Errorf("start banners = %d, want 1", n)
	}
	if got := f.h.Server.Settings().HardStopAt(); !got.Equal(stopAt) {
		t.Errorf("stop time = %v, want unchanged %v", got, stopAt)
	}
}

// Seam: spend crossing the hard limit in normal work still stops agents at once.
func TestHardLimitGrace_SpendCrossingStillLatchesAtOnce(t *testing.T) {
	t.Parallel()
	f := startGraceServer(t, time.Hour)
	f.h.Server.Budget().RecordSpend("more", 15)
	if st := f.h.Server.Budget().Status(time.Now()); !st.HardLatched || !f.h.Server.Settings().HardStopAt().IsZero() {
		t.Errorf("status = %+v, want latched at once with no countdown", st)
	}
}
