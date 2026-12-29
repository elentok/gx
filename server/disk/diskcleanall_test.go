package disk_test

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/schedules"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
)

// startCleanupSchedule runs a server with a switched-on Cleanup Schedule due at
// 09:00 tomorrow, then moves its clock past that time.
func startCleanupSchedule(t *testing.T, r *cleanRig, clock *rigs.SchedulesClock) schedules.Key {
	t.Helper()
	s, err := schedrec.NewStore(r.store).WithClock(clock.Now).Create("plain", schedrec.Schedule{
		Name: "Clean", Action: schedrec.ActionCleanup, Days: []time.Weekday{0, 1, 2, 3, 4, 5, 6}, Times: []string{"09:00"}, LateLimitHours: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	key := schedules.Key{Project: s.Project, Slug: s.Slug}
	if err := r.h.Server.Schedules().Enable(key, clock.Now()); err != nil {
		t.Fatal(err)
	}
	day := time.Now().AddDate(0, 0, 1)
	clock.Set(time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 30, 0, time.Local))
	return key
}

func cleanupClock() *rigs.SchedulesClock {
	day := time.Now().AddDate(0, 0, 1)
	return rigs.NewSchedulesClock(time.Date(day.Year(), day.Month(), day.Day(), 8, 0, 0, 0, time.Local))
}

func runOutput(t *testing.T, r *cleanRig, key schedules.Key, want schedules.RunStatus) string {
	t.Helper()
	var rec schedules.ShellRun
	servertest.WaitFor(t, 10*time.Second, "cleanup run "+string(want), func() bool {
		runs := r.h.Server.Schedules().ShellRuns().Recent(key, 5)
		if len(runs) != 1 || runs[0].Status != want {
			return false
		}
		rec = runs[0]
		return true
	})
	out, err := os.ReadFile(rec.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func withCleanupClock(clock *rigs.SchedulesClock) func(*server.Config) {
	return func(c *server.Config) {
		rigs.WithSchedulesClock(clock)(c)
		c.SchedulesLoad = func() float64 { return 0 }
	}
}

func TestDiskCleanAll_CleansEveryDiskAndSkipsOneWithoutCommand(t *testing.T) {
	t.Parallel()
	clock := cleanupClock()
	r := startCleanRig(t, map[string]string{"plain": "", "quiet": noCmd}, 0, 1*gb, withCleanupClock(clock))
	r.disks.Put(r.repos["plain"], "d1", "Disk One", 50*gb)
	r.disks.Put(r.repos["quiet"], "d2", "Disk Two", 50*gb)
	servertest.Await(t, func() bool { return r.disks.Reads() >= 2 })
	key := startCleanupSchedule(t, r, clock)

	out := runOutput(t, r, key, schedules.RunPassed)

	lines := strings.Split(strings.TrimSpace(out), "\n")
	// The rig's other paths share one more disk, so the lines are checked by prefix.
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "Disk One: freed 0 bytes") || lines[1] != "Disk Two: skipped, no cleanup command" {
		t.Errorf("output = %q, want one line per disk in order", out)
	}
	if !slices.Contains(r.clean.recorded(), "go clean -cache @ "+r.repos["plain"]) {
		t.Errorf("calls = %v, want a clean of the disk with a command", r.clean.recorded())
	}
	if slices.ContainsFunc(r.clean.recorded(), func(c string) bool { return strings.HasSuffix(c, r.repos["quiet"]) }) {
		t.Errorf("calls = %v, want no clean of the disk without a command", r.clean.recorded())
	}
}

func TestDiskCleanAll_RunLimitStopsTheRunningCommand(t *testing.T) {
	t.Parallel()
	clock := cleanupClock()
	r := startCleanRig(t, map[string]string{"plain": ""}, 0, 1*gb, withCleanupClock(clock))
	r.disks.Put(r.repos["plain"], "d1", "Disk One", 50*gb)
	servertest.Await(t, func() bool { return r.disks.Reads() >= 1 })
	r.clean.blockUntilCleanup(t)
	r.clean.stopOnCancel = true
	key := startCleanupSchedule(t, r, clock)
	servertest.Await(t, func() bool { return len(r.clean.recorded()) > 0 })

	clock.Set(clock.Now().Add(7 * time.Hour)) // past the 6 hour run limit

	out := runOutput(t, r, key, schedules.RunFailed)
	if !strings.Contains(out, `Disk One: failed, command "go clean -cache"`) {
		t.Errorf("output = %q, want the cut-off command named", out)
	}
}

func TestDiskCleanAll_FailedCommandFailsTheRun(t *testing.T) {
	t.Parallel()
	clock := cleanupClock()
	r := startCleanRig(t, map[string]string{"plain": ""}, 0, 1*gb, withCleanupClock(clock))
	r.disks.Put(r.repos["plain"], "d1", "Disk One", 50*gb)
	servertest.Await(t, func() bool { return r.disks.Reads() >= 1 })
	r.clean.mu.Lock()
	r.clean.err = errors.New("boom")
	r.clean.mu.Unlock()
	key := startCleanupSchedule(t, r, clock)

	out := runOutput(t, r, key, schedules.RunFailed)

	if !strings.Contains(out, `Disk One: failed, command "go clean -cache"`) {
		t.Errorf("output = %q, want the failed command named", out)
	}
}

func TestDiskCleanAll_FailedDiskDoesNotStopTheNextDisk(t *testing.T) {
	t.Parallel()
	clock := cleanupClock()
	r := startCleanRig(t, map[string]string{"plain": "", "other": ""}, 0, 1*gb, withCleanupClock(clock))
	r.disks.Put(r.repos["plain"], "d1", "Disk One", 50*gb)
	r.disks.Put(r.repos["other"], "d2", "Disk Two", 50*gb)
	servertest.Await(t, func() bool { return r.disks.Reads() >= 2 })
	r.clean.mu.Lock()
	r.clean.failDirs = map[string]bool{r.repos["plain"]: true}
	r.clean.mu.Unlock()
	key := startCleanupSchedule(t, r, clock)

	out := runOutput(t, r, key, schedules.RunFailed)

	lines := strings.Split(strings.TrimSpace(out), "\n")
	// The rig's other paths share one more disk, so the lines are checked by prefix.
	if len(lines) < 2 || !strings.HasPrefix(lines[0], `Disk One: failed, command "go clean -cache"`) || !strings.HasPrefix(lines[1], "Disk Two: freed ") {
		t.Errorf("output = %q, want Disk One failed and then Disk Two cleaned", out)
	}
	for _, name := range []string{"plain", "other"} {
		if !slices.Contains(r.clean.recorded(), "go clean -cache @ "+r.repos[name]) {
			t.Errorf("calls = %v, want a clean of %s", r.clean.recorded(), name)
		}
	}
}
