package limits_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/servertest"
)

const (
	slowRate = 30 * time.Minute
	fastRate = 15 * time.Minute
)

// wakeUp is one wake-up the timer asked for; sending on fire ends the wait.
type wakeUp struct {
	delay time.Duration
	fire  chan time.Time
}

// readPrograms are fake claude and codex programs that print what the test last
// set and log each launch.
type readPrograms struct {
	dir     string
	missing bool
}

// timerRig holds the clock and the wake-ups of a server's reading timer.
type timerRig struct {
	t *testing.T
	h *servertest.Harness
	readPrograms

	mu    sync.Mutex
	clock time.Time
	wakes chan wakeUp
}

func newTimerRig(t *testing.T) *timerRig {
	t.Helper()
	r := &timerRig{
		t:            t,
		readPrograms: readPrograms{dir: t.TempDir()},
		clock:        time.Now().Truncate(time.Second),
		wakes:        make(chan wakeUp, 32),
	}
	for name, before := range map[string]string{"claude": "", "codex": "read -r a; read -r b; read -r c\n"} {
		script := "#!/bin/sh\n" + before +
			"echo run >> '" + r.path(name+".runs") + "'\n" +
			"exec /bin/cat '" + r.path(name+".out") + "'\n"
		if err := os.WriteFile(r.path(name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	r.claude(40, 5)
	r.codex(12, 7)
	return r
}

func (r *timerRig) path(name string) string { return filepath.Join(r.dir, name) }

func (r *timerRig) write(name, content string) {
	r.t.Helper()
	if err := os.WriteFile(r.path(name), []byte(content+"\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

// claude sets Claude's answer; a negative percent leaves the window out.
func (r *timerRig) claude(fiveHour, weekly int) {
	var windows []string
	for kind, percent := range map[string]int{"session": fiveHour, "weekly_all": weekly} {
		if percent >= 0 {
			windows = append(windows, fmt.Sprintf(`{"kind":%q,"percent":%d,"resets_at":"2099-01-01T00:00:00+00:00"}`, kind, percent))
		}
	}
	r.write("claude.out", `{"type":"assistant","usage_report":{"rate_limits":{"limits":[`+strings.Join(windows, ",")+`]}}}`)
}

// codex is claude for Codex.
func (r *timerRig) codex(fiveHour, weekly int) {
	window := func(name string, percent, minutes int) string {
		if percent < 0 {
			return fmt.Sprintf(`%q:null`, name)
		}
		return fmt.Sprintf(`%q:{"usedPercent":%d,"windowDurationMins":%d,"resetsAt":4070908800}`, name, percent, minutes)
	}
	r.write("codex.out", `{"id":2,"result":{"rateLimits":{`+window("primary", fiveHour, 300)+","+window("secondary", weekly, 10080)+`}}}`)
}

// breakPrograms makes every later reading fail.
func (r *timerRig) breakPrograms() {
	r.t.Helper()
	for _, name := range []string{"claude.out", "codex.out"} {
		if err := os.Remove(r.path(name)); err != nil {
			r.t.Fatal(err)
		}
	}
}

// assertRuns checks how many times each program was launched.
func (r *timerRig) assertRuns(want int) {
	r.t.Helper()
	for _, name := range []string{"claude", "codex"} {
		data, err := os.ReadFile(r.path(name + ".runs"))
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			r.t.Fatal(err)
		}
		if got := strings.Count(string(data), "run"); got != want {
			r.t.Errorf("%s launches = %d, want %d", name, got, want)
		}
	}
}

func (r *timerRig) now() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.clock
}

func (r *timerRig) advance(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.clock = r.clock.Add(d)
}

func (r *timerRig) after(d time.Duration) <-chan time.Time {
	w := wakeUp{delay: d, fire: make(chan time.Time, 1)}
	r.wakes <- w
	return w.fire
}

func (r *timerRig) start() {
	r.t.Helper()
	r.h = servertest.Start(r.t,
		servertest.WithLimitsReads(servertest.LimitsReads{Now: r.now, After: r.after}),
		func(c *server.Config) {
			c.LookPath = func(file string) (string, error) {
				if file != "claude" && file != "codex" {
					return (&servertest.Programs{}).LookPath(file)
				}
				if r.missing {
					return "", errors.New(file + ": not found")
				}
				return r.path(file), nil
			}
		})
}

// wake waits for the timer's next wake-up and checks the delay it asked for. A
// reading the timer takes on its own is over by then.
func (r *timerRig) wake(delay time.Duration) wakeUp {
	r.t.Helper()
	select {
	case w := <-r.wakes:
		if w.delay != delay {
			r.t.Fatalf("wake-up delay = %s, want %s", w.delay, delay)
		}
		return w
	case <-time.After(10 * time.Second):
		r.t.Fatalf("timed out waiting for a wake-up in %s", delay)
		return wakeUp{}
	}
}

// elapse moves the clock by d and ends w's wait.
func (r *timerRig) elapse(w wakeUp, d time.Duration) {
	r.advance(d)
	w.fire <- r.now()
}

// restartAfter saves a last attempt of age old and restarts the server.
func (r *timerRig) restartAfter(old time.Duration) {
	r.t.Helper()
	if err := r.h.Stop(); err != nil {
		r.t.Fatal(err)
	}
	if err := limits.SeedReadState(r.h.StateDir, limits.ReadState{LastAttempt: r.now().Add(-old).Unix()}); err != nil {
		r.t.Fatal(err)
	}
	r.h.Restart(r.t)
}

func (r *timerRig) assertClaudeFiveHour(want float64) {
	r.t.Helper()
	w := usageSummary(r.t, r.h).Limits.FiveHour
	if w == nil || w.UsedPercentage != want {
		r.t.Errorf("claude 5h = %+v, want %v%%", w, want)
	}
}

func TestLimitsTimer_ReadsAtTheDueTime(t *testing.T) {
	r := newTimerRig(t)
	r.start()
	w := r.wake(slowRate)
	r.assertRuns(1)

	r.claude(50, 5)
	r.elapse(w, slowRate)

	r.wake(slowRate)
	r.assertRuns(2)
	r.assertClaudeFiveHour(50)
}

func TestLimitsTimer_NoReadingBeforeDue(t *testing.T) {
	r := newTimerRig(t)
	r.start()
	w := r.wake(slowRate)

	r.elapse(w, slowRate-time.Minute)
	w = r.wake(time.Minute)
	r.assertRuns(1)

	r.elapse(w, time.Minute)
	r.wake(slowRate)
	r.assertRuns(2)
}

func TestLimitsTimer_RateFollowsTheLastReading(t *testing.T) {
	tests := []struct {
		name          string
		claude, codex [2]int
		want          time.Duration
	}{
		{"all at 85", [2]int{85, 85}, [2]int{85, 85}, slowRate},
		{"claude 5h at 86", [2]int{86, 5}, [2]int{12, 7}, fastRate},
		{"claude weekly at 86", [2]int{40, 86}, [2]int{12, 7}, fastRate},
		{"codex 5h at 86", [2]int{40, 5}, [2]int{86, 7}, fastRate},
		{"codex weekly at 86", [2]int{40, 5}, [2]int{12, 86}, fastRate},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newTimerRig(t)
			r.claude(tc.claude[0], tc.claude[1])
			r.codex(tc.codex[0], tc.codex[1])
			r.start()
			r.wake(tc.want)
		})
	}

	t.Run("a cleared window counts as 0", func(t *testing.T) {
		r := newTimerRig(t)
		r.claude(90, 5)
		r.codex(90, 7)
		r.start()
		w := r.wake(fastRate)

		r.claude(-1, 5)
		r.codex(-1, 7)
		r.elapse(w, fastRate)

		r.wake(slowRate)
	})
}

func TestLimitsTimer_FailureIsAnAttempt(t *testing.T) {
	r := newTimerRig(t)
	r.breakPrograms()
	r.start()
	w := r.wake(slowRate)
	r.assertRuns(1)

	r.elapse(w, 0)
	w = r.wake(slowRate)
	r.assertRuns(1)

	r.elapse(w, slowRate)
	r.wake(slowRate)
	r.assertRuns(2)
}

func TestLimitsTimer_ManualReadingRestartsTheInterval(t *testing.T) {
	r := newTimerRig(t)
	r.start()
	r.wake(slowRate)

	r.advance(10 * time.Minute)
	r.claude(90, 5)
	if _, err := r.h.Server.Limits().Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}

	r.wake(fastRate)
	r.assertRuns(2)
}

func TestLimitsTimer_SkippedNeverCountsAsAnAttempt(t *testing.T) {
	r := newTimerRig(t)
	r.missing = true
	r.start()
	r.wake(slowRate)

	// The saved attempt stays old, so each start reads at once and arms a full
	// interval; a skip that saved one would leave 20 minutes after the second.
	r.restartAfter(2 * time.Hour)
	r.wake(slowRate)
	r.advance(10 * time.Minute)
	r.h.Restart(t)
	r.wake(slowRate)
}

func TestLimitsTimer_RestartRule(t *testing.T) {
	r := newTimerRig(t)
	r.claude(90, 5)
	r.start()
	r.wake(fastRate)
	r.assertRuns(1)

	// The stored 90% makes the fast rate apply at start.
	r.restartAfter(10 * time.Minute)
	r.wake(fastRate - 10*time.Minute)
	r.assertRuns(1)

	r.restartAfter(fastRate + time.Minute)
	r.wake(fastRate)
	r.assertRuns(2)
}

func TestLimitsTimer_OneWakeUpPerCycle(t *testing.T) {
	r := newTimerRig(t)
	r.start()
	w := r.wake(slowRate)
	for range 3 {
		r.elapse(w, slowRate)
		w = r.wake(slowRate)
	}

	// Stopping ends the loop, so nothing can ask after this.
	if err := r.h.Stop(); err != nil {
		t.Fatal(err)
	}
	if extra := len(r.wakes); extra != 0 {
		t.Errorf("%d wake-ups beyond one per cycle", extra)
	}
	r.assertRuns(4)
}
