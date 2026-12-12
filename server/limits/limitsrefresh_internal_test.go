package limits

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
)

const (
	claudeAnswer = `cat <<'EOF'
{"type":"assistant","usage_report":{"rate_limits":{"limits":[{"kind":"session","percent":41,"resets_at":"2026-12-01T20:20:00+00:00"},{"kind":"weekly_all","percent":5,"resets_at":"2026-12-05T12:00:00+00:00"}]}}}
EOF`
	codexAnswer = `read -r init
read -r initialized
read -r request
echo '{"id":2,"result":{"rateLimits":{"primary":{"usedPercent":12,"windowDurationMins":300,"resetsAt":1796156400},"secondary":{"usedPercent":7,"windowDurationMins":10080,"resetsAt":1796472000}}}}'`
	failingAnswer = "exit 0"
	// held runs the answer only once the test releases it.
	held = `echo $$ > "$FAKE_DIR/pid"
while [ ! -f "$FAKE_DIR/release" ]; do sleep 0.02; done
`
)

var (
	claudeWindows = wire.LimitsReport{FiveHour: readingWindow(41, 1796156400), SevenDay: readingWindow(5, 1796472000)}
	codexWindows  = wire.LimitsReport{FiveHour: readingWindow(12, 1796156400), SevenDay: readingWindow(7, 1796472000)}
	oldWindow     = wire.LimitWindow{UsedPercentage: 90, ResetsAt: 1796000000, ReceivedAt: 1795990000}
)

// refreshEnv is a server env whose PATH holds the given fakes and no other
// reading program.
func refreshEnv(fakes ...fakeProvider) []string {
	var dirs []string
	for _, f := range fakes {
		dirs = append(dirs, f.dir)
	}
	return []string{"PATH=" + strings.Join(append(dirs, "/usr/bin", "/bin"), ":")}
}

// seedOld stores a number for every window, as an earlier reading would.
func (r *usageRig) seedOld() {
	r.t.Helper()
	old := oldWindow
	if err := SeedState(r.stateDir, wire.LimitsReport{FiveHour: &old, SevenDay: &old}); err != nil {
		r.t.Fatal(err)
	}
	samples := map[string][]wire.LimitSample{}
	for _, id := range []string{wire.LimitIDCodex5h, wire.LimitIDCodexWeekly} {
		samples[id] = []wire.LimitSample{{LimitID: id, UsedPercentage: old.UsedPercentage, ResetsAt: old.ResetsAt, ReceivedAt: old.ReceivedAt}}
	}
	if err := SeedHistory(r.stateDir, samples); err != nil {
		r.t.Fatal(err)
	}
}

func mustRefresh(t *testing.T, l *Limits) Reading {
	t.Helper()
	got, err := l.Refresh(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func assertProvider(t *testing.T, name string, got wire.UsageRefreshProvider, state wire.UsageRefreshState, windows wire.LimitsReport) {
	t.Helper()
	if want := (wire.UsageRefreshProvider{State: state, LimitsReport: windows}); !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %q %+v / %+v, want %q", name, got.State, got.FiveHour, got.SevenDay, state)
	}
}

func percent(w *wire.LimitWindow) float64 {
	if w == nil {
		return -1
	}
	return w.UsedPercentage
}

// assertStored checks the stored percentages; -1 means no window.
func assertStored(t *testing.T, l *Limits, claude5h, claudeWeekly, codex5h, codexWeekly float64) {
	t.Helper()
	claude := l.store.read()
	codex := func(id string) float64 {
		s, ok := l.history.Latest(id)
		if !ok {
			return -1
		}
		return s.UsedPercentage
	}
	got := []float64{percent(claude.FiveHour), percent(claude.SevenDay), codex(wire.LimitIDCodex5h), codex(wire.LimitIDCodexWeekly)}
	if want := []float64{claude5h, claudeWeekly, codex5h, codexWeekly}; !slices.Equal(got, want) {
		t.Errorf("stored claude 5h, claude weekly, codex 5h, codex weekly = %v, want %v", got, want)
	}
}

// waitHeld returns once a held fake is mid-run.
func waitHeld(t *testing.T, f fakeProvider) {
	t.Helper()
	testutil.WaitFor(t, 10*time.Second, "the fake to start", func() bool {
		_, ok := f.pgid()
		return ok
	})
}

func release(t *testing.T, f fakeProvider) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

type refreshResult struct {
	reading Reading
	err     error
}

func startRefresh(ctx context.Context, l *Limits) <-chan refreshResult {
	done := make(chan refreshResult, 1)
	go func() {
		got, err := l.Refresh(ctx)
		done <- refreshResult{got, err}
	}()
	return done
}

func await[T any](t *testing.T, ch <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(20 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		panic("unreachable")
	}
}

func subscribe(t *testing.T, l *Limits) <-chan wire.Event {
	t.Helper()
	events, cancel, err := l.events.Subscribe(l.events.CurrentSeq())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return events
}

// waitReadEnded returns the types of the events up to the reading's end.
func waitReadEnded(t *testing.T, events <-chan wire.Event) []string {
	t.Helper()
	var types []string
	for {
		ev := await(t, events, "the reading to end")
		types = append(types, ev.Type)
		if ev.Type == wire.EventLimitsReadEnded {
			return types
		}
	}
}

func count(types []string, typ string) int {
	n := 0
	for _, got := range types {
		if got == typ {
			n++
		}
	}
	return n
}

func TestRefresh_BothProvidersSucceed(t *testing.T) {
	r := newUsageRig(t)
	r.seedOld()
	claude, codex := newFakeProvider(t, "claude", claudeAnswer), newFakeProvider(t, "codex", codexAnswer)
	l := r.limits(refreshEnv(claude, codex), 0)
	events := subscribe(t, l)
	before := time.Now().Unix()

	got := mustRefresh(t, l)

	assertProvider(t, "claude", got.Claude, wire.UsageRefreshStateOK, claudeWindows)
	assertProvider(t, "codex", got.Codex, wire.UsageRefreshStateOK, codexWindows)
	assertStored(t, l, 41, 5, 12, 7)
	if s := l.history.Samples(wire.LimitIDClaude5h); len(s) != 1 {
		t.Errorf("claude 5h samples = %+v, want one", s)
	}
	status := l.readStatus()
	for name, at := range map[string]int64{"attempt": status.state.LastAttempt, "claude": status.state.ClaudeReadAt, "codex": status.state.CodexReadAt} {
		if at < before || at > time.Now().Unix() {
			t.Errorf("%s time = %d, want now", name, at)
		}
	}
	if status.claudeFailed || status.codexFailed {
		t.Errorf("failed flags = %v %v, want off", status.claudeFailed, status.codexFailed)
	}
	if types := waitReadEnded(t, events); count(types, wire.EventLimitsChanged) == 0 {
		t.Errorf("events = %v, want %s", types, wire.EventLimitsChanged)
	}
}

func TestRefresh_OneFailsOtherStays(t *testing.T) {
	r := newUsageRig(t)
	r.seedOld()
	if err := SeedReadState(r.stateDir, ReadState{LastAttempt: 100, ClaudeReadAt: 100, CodexReadAt: 100}); err != nil {
		t.Fatal(err)
	}
	claude, codex := newFakeProvider(t, "claude", failingAnswer), newFakeProvider(t, "codex", codexAnswer)
	l := r.limits(refreshEnv(claude, codex), 0)

	got := mustRefresh(t, l)

	assertProvider(t, "claude", got.Claude, wire.UsageRefreshStateFailed, wire.LimitsReport{})
	assertProvider(t, "codex", got.Codex, wire.UsageRefreshStateOK, codexWindows)
	assertStored(t, l, 90, 90, 12, 7)
	status := l.readStatus()
	if !status.claudeFailed || status.codexFailed {
		t.Errorf("failed flags = %v %v, want claude only", status.claudeFailed, status.codexFailed)
	}
	if status.state.ClaudeReadAt != 100 || status.state.CodexReadAt <= 100 || status.state.LastAttempt <= 100 {
		t.Errorf("read state = %+v, want claude's time unmoved", status.state)
	}

	// A success clears the flag. The next reading uses a claude that answers.
	l.env = refreshEnv(newFakeProvider(t, "claude", claudeAnswer), codex)
	l.lookPath = envLookup(l.env)
	mustRefresh(t, l)
	if l.readStatus().claudeFailed {
		t.Error("claude is still failed after a success")
	}
}

func TestRefresh_SkippedProviderClearsWindows(t *testing.T) {
	r := newUsageRig(t)
	r.seedOld()
	if err := SeedReadState(r.stateDir, ReadState{LastAttempt: 100, CodexReadAt: 100}); err != nil {
		t.Fatal(err)
	}
	l := r.limits(refreshEnv(newFakeProvider(t, "claude", claudeAnswer)), 0)

	got := mustRefresh(t, l)

	assertProvider(t, "claude", got.Claude, wire.UsageRefreshStateOK, claudeWindows)
	assertProvider(t, "codex", got.Codex, wire.UsageRefreshStateSkipped, wire.LimitsReport{})
	assertStored(t, l, 41, 5, -1, -1)
	status := l.readStatus()
	if status.codexFailed || status.state.CodexReadAt != 100 {
		t.Errorf("codex failed = %v, read at %d, want off and unmoved", status.codexFailed, status.state.CodexReadAt)
	}
}

func TestRefresh_BothSkippedSavesNothing(t *testing.T) {
	r := newUsageRig(t)
	r.seedOld()
	l := r.limits(refreshEnv(), 0)

	got := mustRefresh(t, l)

	assertProvider(t, "claude", got.Claude, wire.UsageRefreshStateSkipped, wire.LimitsReport{})
	assertProvider(t, "codex", got.Codex, wire.UsageRefreshStateSkipped, wire.LimitsReport{})
	assertStored(t, l, -1, -1, -1, -1)
	if status := l.readStatus(); status != (readStatus{}) {
		t.Errorf("status = %+v, want empty", status)
	}
	if _, err := os.Stat(filepath.Join(r.stateDir, limitReadsFile)); !os.IsNotExist(err) {
		t.Errorf("stat %s = %v, want no file", limitReadsFile, err)
	}
}

// waitedContext closes waiting when Done is first asked for, which a caller of
// Refresh does only once it is part of a flight.
type waitedContext struct {
	context.Context
	waiting chan struct{}
}

func (c waitedContext) Done() <-chan struct{} {
	close(c.waiting)
	return nil
}

func TestRefresh_SecondCallJoinsTheRunningReading(t *testing.T) {
	claude := newFakeProvider(t, "claude", held+claudeAnswer)
	codex := newFakeProvider(t, "codex", codexAnswer)
	l := newUsageRig(t).limits(refreshEnv(claude, codex), 0)
	first := startRefresh(context.Background(), l)
	waitHeld(t, claude)

	joining := waitedContext{context.Background(), make(chan struct{})}
	second := startRefresh(joining, l)
	await(t, joining.waiting, "the second call to join")
	release(t, claude)

	a, b := await(t, first, "the first call"), await(t, second, "the second call")
	if a.err != nil || b.err != nil || !reflect.DeepEqual(a.reading, b.reading) {
		t.Errorf("results = %+v / %+v", a, b)
	}
	assertProvider(t, "claude", a.reading.Claude, wire.UsageRefreshStateOK, claudeWindows)
	for name, f := range map[string]fakeProvider{"claude": claude, "codex": codex} {
		if got := f.read(t, "count"); got != "run\n" {
			t.Errorf("%s count file = %q, want one run", name, got)
		}
	}
}

func TestRefresh_CallerCancelDoesNotCancelFlight(t *testing.T) {
	claude := newFakeProvider(t, "claude", held+claudeAnswer)
	l := newUsageRig(t).limits(refreshEnv(claude), 0)
	events := subscribe(t, l)
	ctx, cancel := context.WithCancel(context.Background())
	done := startRefresh(ctx, l)
	waitHeld(t, claude)

	cancel()
	if got := await(t, done, "the cancelled call"); got.err != context.Canceled {
		t.Fatalf("err = %v, want context.Canceled", got.err)
	}
	release(t, claude)

	waitReadEnded(t, events)
	assertStored(t, l, 41, 5, -1, -1)
}

func TestRefresh_StopKillsTheReading(t *testing.T) {
	claude := newFakeProvider(t, "claude", held+claudeAnswer)
	codex := newFakeProvider(t, "codex", held+codexAnswer)
	l := newUsageRig(t).limits(refreshEnv(claude, codex), 0)
	done := startRefresh(context.Background(), l)
	waitHeld(t, claude)
	waitHeld(t, codex)

	l.Stop()

	got := await(t, done, "the call to return")
	assertProvider(t, "claude", got.reading.Claude, wire.UsageRefreshStateFailed, wire.LimitsReport{})
	assertProvider(t, "codex", got.reading.Codex, wire.UsageRefreshStateFailed, wire.LimitsReport{})
	claude.assertGroupGone(t)
	codex.assertGroupGone(t)
	if _, err := l.Refresh(context.Background()); err != context.Canceled {
		t.Errorf("Refresh after Stop = %v, want context.Canceled", err)
	}
	if got := claude.read(t, "count"); got != "run\n" {
		t.Errorf("claude count file = %q, want one run", got)
	}
	if status := l.readStatus(); status.state != (ReadState{}) {
		t.Errorf("read state after Stop = %+v, want no attempt", status.state)
	}
}

func TestRefresh_TimeoutFails(t *testing.T) {
	claude := newFakeProvider(t, "claude", held+claudeAnswer)
	l := newUsageRig(t).limits(refreshEnv(claude), 0)
	l.cfg.ReadingTimeout = 100 * time.Millisecond

	got := mustRefresh(t, l)

	assertProvider(t, "claude", got.Claude, wire.UsageRefreshStateFailed, wire.LimitsReport{})
}

func TestRefresh_PublishesStartedAndEnded(t *testing.T) {
	claude := newFakeProvider(t, "claude", held+claudeAnswer)
	l := newUsageRig(t).limits(refreshEnv(claude), 0)
	events := subscribe(t, l)
	done := startRefresh(context.Background(), l)

	if ev := await(t, events, "the started event"); ev.Type != wire.EventLimitsReadStarted {
		t.Fatalf("event = %q, want %q", ev.Type, wire.EventLimitsReadStarted)
	}
	waitHeld(t, claude)
	joining := waitedContext{context.Background(), make(chan struct{})}
	second := startRefresh(joining, l)
	await(t, joining.waiting, "the second call to join")
	release(t, claude)

	types := waitReadEnded(t, events)
	// Nothing is stored after the ended event, so these are the final numbers.
	assertStored(t, l, 41, 5, -1, -1)
	await(t, done, "the first call")
	await(t, second, "the second call")
	if n := count(types, wire.EventLimitsReadStarted); n != 0 {
		t.Errorf("events after started = %v, want no second start", types)
	}
}

func TestRefresh_ReadStateSurvivesRestart(t *testing.T) {
	r := newUsageRig(t)
	claude, codex := newFakeProvider(t, "claude", claudeAnswer), newFakeProvider(t, "codex", failingAnswer)
	first := r.limits(refreshEnv(claude, codex), 0)
	mustRefresh(t, first)
	saved := first.readStatus()
	if saved.state.ClaudeReadAt == 0 || !saved.codexFailed {
		t.Fatalf("status = %+v, want a claude time and codex failed", saved)
	}
	first.Stop()

	got := r.server().readStatus()

	if want := (readStatus{state: saved.state}); got != want {
		t.Errorf("status after restart = %+v, want %+v", got, want)
	}

	seeded := ReadState{LastAttempt: 300, ClaudeReadAt: 200, CodexReadAt: 100}
	if err := SeedReadState(r.stateDir, seeded); err != nil {
		t.Fatal(err)
	}
	if got := r.server().readStatus().state; got != seeded {
		t.Errorf("seeded state = %+v, want %+v", got, seeded)
	}
}

func TestDueAfter_ClaudeSpendRate(t *testing.T) {
	now := time.Unix(1796000000, 0)
	at := func(ago time.Duration) func() (time.Time, bool) {
		return func() (time.Time, bool) { return now.Add(-ago), true }
	}
	tests := []struct {
		name         string
		spendAt      func() (time.Time, bool)
		window, hold float64
		want         time.Duration
	}{
		{"recent spend", at(5 * time.Minute), 0, 0, 15 * time.Minute},
		{"old spend", at(20 * time.Minute), 0, 0, 30 * time.Minute},
		{"exactly 15 minutes is not recent", at(15 * time.Minute), 0, 0, 30 * time.Minute},
		{"unset", nil, 0, 0, 30 * time.Minute},
		{"near limit without spend", nil, 90, 0, 15 * time.Minute},
		{"near limit with spend", at(time.Minute), 90, 0, 15 * time.Minute},
		{"spend hold with spend", at(time.Minute), 0, 250, 5 * time.Minute},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := newUsageRig(t).server()
			l.cfg.ReadNow, l.cfg.ClaudeSpendAt = func() time.Time { return now }, tc.spendAt
			l.store.state.FiveHour = &wire.LimitWindow{UsedPercentage: tc.window}
			if _, err := l.spend.Apply(&spendlimit.Limit{Used: tc.hold, Limit: 250}, now.Unix()); err != nil {
				t.Fatal(err)
			}
			if got := l.dueAfter(now).Sub(now); got != tc.want {
				t.Errorf("due after %v, want %v", got, tc.want)
			}
		})
	}
}
