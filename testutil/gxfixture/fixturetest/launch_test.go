package fixturetest

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/check"
)

func TestHangLimitMatchesRepoChecks(t *testing.T) {
	_, data, err := check.RepoChecks(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Test struct {
			Limits struct{ Hang string }
		}
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	got, err := time.ParseDuration(cfg.Test.Limits.Hang)
	if err != nil {
		t.Fatal(err)
	}
	if got != hangLimit {
		t.Fatalf("hangLimit = %s, %s checks.test.limits.hang = %s: update the constant", hangLimit, check.MainConfigPath, got)
	}
}

func TestBudgetIsUnderHangLimit(t *testing.T) {
	if TestBudget >= hangLimit {
		t.Fatalf("TestBudget %s must stay under the hang limit %s", TestBudget, hangLimit)
	}
	if startTimeout >= TestBudget {
		t.Fatalf("startTimeout %s must leave part of TestBudget %s for the poll", startTimeout, TestBudget)
	}
}

func TestBudgetLeftWithNoStartTimeIsTheWholeBudget(t *testing.T) {
	if got := (&Running{}).BudgetLeft(); got != TestBudget {
		t.Fatalf("BudgetLeft = %s, want %s", got, TestBudget)
	}
}

func TestCapParallel(t *testing.T) {
	f := flag.Lookup("test.parallel")
	orig := f.Value.String()
	t.Cleanup(func() { _ = f.Value.Set(orig) })
	for _, c := range []struct{ in, want string }{{"16", "4"}, {"2", "2"}, {"4", "4"}} {
		_ = f.Value.Set(c.in)
		capParallel(4)
		if got := f.Value.String(); got != c.want {
			t.Errorf("parallel %s capped to %s, want %s", c.in, got, c.want)
		}
	}
}

// acquireAsync starts an acquire and returns a channel that yields its release.
func acquireAsync(t *testing.T, dir string, slots int) <-chan func() {
	ch := make(chan func(), 1)
	go func() {
		release, err := acquireLaunchSlot(dir, slots, time.Time{})
		if err != nil {
			t.Error(err)
			return
		}
		ch <- release
	}()
	return ch
}

func assertWaits(t *testing.T, ch <-chan func()) {
	t.Helper()
	select {
	case <-ch:
		t.Fatal("acquire returned while every slot was held")
	case <-time.After(150 * time.Millisecond):
	}
}

func TestAcquireLaunchSlot_OneSlotBlocksUntilReleased(t *testing.T) {
	dir := t.TempDir()
	first, err := acquireLaunchSlot(dir, 1, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	second := acquireAsync(t, dir, 1)
	assertWaits(t, second)
	first()
	select {
	case release := <-second:
		release()
	case <-time.After(5 * time.Second):
		t.Fatal("second acquire did not return after release")
	}
}

func TestAcquireLaunchSlot_TwoSlotsAdmitTwoAndWaitOnThird(t *testing.T) {
	dir := t.TempDir()
	a, err := acquireLaunchSlot(dir, 2, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	b, err := acquireLaunchSlot(dir, 2, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	third := acquireAsync(t, dir, 2)
	assertWaits(t, third)
	a()
	select {
	case release := <-third:
		release()
	case <-time.After(5 * time.Second):
		t.Fatal("third acquire did not return after release")
	}
	b()
}

func TestAcquireLaunchSlot_DoubleReleaseKeepsOthersSlot(t *testing.T) {
	dir := t.TempDir()
	first, err := acquireLaunchSlot(dir, 1, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	first()
	second, err := acquireLaunchSlot(dir, 1, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	first() // must not free second's slot
	third := acquireAsync(t, dir, 1)
	assertWaits(t, third)
	second()
	select {
	case release := <-third:
		release()
	case <-time.After(5 * time.Second):
		t.Fatal("third acquire did not return after release")
	}
}

func TestAcquireLaunchSlot_GivesUpAtTheDeadline(t *testing.T) {
	dir := t.TempDir()
	held, err := acquireLaunchSlot(dir, 1, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	defer held()
	release, err := acquireLaunchSlot(dir, 1, time.Now().Add(50*time.Millisecond))
	if err == nil {
		release()
		t.Fatal("acquire succeeded while every slot was held")
	}
	if want := "all 1 launch slots stayed busy for "; !strings.Contains(err.Error(), want) {
		t.Errorf("err = %q, want it to hold %q", err, want)
	}
}

func TestAcquireLaunchSlot_FreeSlotSucceedsPastTheDeadline(t *testing.T) {
	release, err := acquireLaunchSlot(t.TempDir(), 1, time.Now().Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	release()
}

func TestBudgetStartupWait(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name     string
		deadline time.Time
		want     time.Duration
	}{
		{"no deadline", time.Time{}, startTimeout},
		{"more left than the start timeout", now.Add(startTimeout + time.Second), startTimeout},
		{"less left than the start timeout", now.Add(time.Second), time.Second},
		{"deadline passed", now.Add(-time.Second), 0},
	} {
		if got := startupWait(now, c.deadline); got != c.want {
			t.Errorf("%s: startupWait = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestExplainStartErr_NamesTheProcessLimit(t *testing.T) {
	err := explainStartErr(&os.PathError{Op: "fork/exec", Path: "gx", Err: syscall.EAGAIN})
	if err == nil || !strings.Contains(err.Error(), "process limit hit") {
		t.Fatalf("err = %v, want the process-limit message", err)
	}
	other := fmt.Errorf("boom")
	if got := explainStartErr(other); got != other {
		t.Errorf("a non-EAGAIN error was rewritten: %v", got)
	}
	if explainStartErr(nil) != nil {
		t.Error("nil became an error")
	}
}
