package schedules

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/elentok/gx/brief/machine"
	"github.com/elentok/gx/check"
	schedrec "github.com/elentok/gx/schedules"
	"github.com/elentok/gx/schedules/dailyrun"
)

// killGrace is how long a command gets to clean up after SIGTERM when its run
// limit passes, before it is killed.
const killGrace = 30 * time.Second

// lastLine is the last non-empty line of the file: the reason a skipping verb
// printed.
func lastLine(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Cleaner cleans every watched disk for the Cleanup action.
type Cleaner interface {
	CleanAll(ctx context.Context, w io.Writer, onWait func(waiting bool)) (failed bool)
}

// ShellRequest is one Shell command run.
type ShellRequest struct {
	// Ctx ends when the run passes its time limit; the child is killed then.
	Ctx        context.Context
	Dir        string
	Command    string
	Env        []string
	OutputPath string
}

// handleShellDue gates a due Shell Schedule on low load. false keeps the
// baseline, so the next check returns to the same set time and the same
// Waiting record.
func (sc *Scheduler) handleShellDue(s schedrec.Schedule, k Key, due, now time.Time) bool {
	rec, load, start, keep := sc.gateShellDue(s, k, due, now)
	if !start {
		return keep
	}
	return sc.startShell(s, k, rec, load, now)
}

// gateShellDue decides skip, wait or go. When start is false, keep is the
// result of handleShellDue; when true, rec and load go on to startShell.
func (sc *Scheduler) gateShellDue(s schedrec.Schedule, k Key, due, now time.Time) (rec ShellRun, load float64, start, keep bool) {
	rec, found := sc.shellRunAt(k, due)
	if found && rec.Status != RunWaiting {
		return rec, 0, false, true
	}
	limit := time.Duration(s.LateLimitHours * float64(time.Hour))
	// A Daily run's Late limit leaves out the time it waited for the slot.
	daily := isDaily(s)
	busy := daily && sc.dailyBusy()
	var slotWaited time.Duration
	if daily {
		slotWaited = sc.slotWaited(k, due, now, busy)
	}
	if now.Sub(due)-slotWaited >= limit {
		if found {
			sc.record(sc.State.ShellRuns().Update(rec.ID, func(r *ShellRun) {
				r.Status, r.Reason, r.Finished = RunSkipped, ReasonLoadStayedHigh, now
			}), k)
		}
		return rec, 0, false, sc.record(sc.State.AppendSkip(k, Skip{SetTime: due, Reason: ReasonLoadStayedHigh, LoggedAt: now}), k)
	}
	if !found {
		id, err := sc.State.ShellRuns().Create(ShellRun{Key: k, SetTime: due, Status: RunWaiting})
		if !sc.record(err, k) {
			return rec, 0, false, false
		}
		rec = ShellRun{ID: id}
	}
	load = sc.load()
	if busy || !check.LowLoad(load) {
		waitingFor := ""
		if busy {
			waitingFor = sc.waitingForSlot(s)
		}
		sc.record(sc.State.ShellRuns().Update(rec.ID, func(r *ShellRun) { r.Load, r.WaitingFor = load, waitingFor }), k)
		return rec, load, false, false
	}
	return rec, load, true, false
}

// startShell picks the command, registers the run under its limit and spawns it.
func (sc *Scheduler) startShell(s schedrec.Schedule, k Key, rec ShellRun, load float64, now time.Time) bool {
	dir, err := sc.projectDir(s.Project)
	if err != nil {
		sc.Log.Warn("shell run project directory unknown", "schedule", s.Slug, "err", err)
		return false
	}
	daily := isDaily(s)
	out := sc.State.OutputPath(rec.ID)
	if !sc.record(sc.State.ShellRuns().Update(rec.ID, func(r *ShellRun) {
		r.Status, r.Started, r.Load, r.OutputPath, r.WaitingFor = RunRunning, now, load, out, ""
	}), k) {
		return false
	}
	ctx, cancel := context.WithCancel(context.Background())
	lim := &runLimit{
		id: rec.ID, key: k, started: now, limit: runLimitOf(s), cancel: cancel,
		daily: daily, noSlot: daily && sc.trunkUnchanged(dir, k),
	}
	command := s.Prompt
	if daily {
		command = dailyCommand(s, out)
		lim.stamp = out + ".lock"
	}
	sc.limitMu.Lock()
	if sc.limits == nil {
		sc.limits = map[string]*runLimit{}
	}
	sc.limits[rec.ID] = lim
	sc.limitMu.Unlock()
	run := sc.RunShell
	switch {
	case s.Action.IsCleanup():
		run = sc.cleanAll(lim)
	case run == nil:
		run = execShell
	}
	go sc.runShell(ShellRequest{Ctx: ctx, Dir: dir, Command: command, Env: os.Environ(), OutputPath: out}, lim, run)
	return true
}

// cleanAll is the run of a Cleanup Schedule: every watched disk is cleaned in
// this process. The Check lock wait moves the limit's start, so it never counts.
func (sc *Scheduler) cleanAll(l *runLimit) func(ShellRequest) (int, error) {
	return func(req ShellRequest) (int, error) {
		if sc.Cleaner == nil {
			return -1, errors.New("no disk cleaner")
		}
		f, err := openOutput(req.OutputPath)
		if err != nil {
			return -1, err
		}
		defer f.Close()
		failed := sc.Cleaner.CleanAll(req.Ctx, f, func(waiting bool) {
			sc.limitMu.Lock()
			defer sc.limitMu.Unlock()
			if waiting {
				l.Pause(sc.now())
				return
			}
			l.Resume(sc.now())
		})
		if failed {
			return 1, nil
		}
		return 0, nil
	}
}

// openOutput creates the output file of a run, and its directory.
func openOutput(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
}

// dailyCommand is the verb of a Daily full check run. The scheduler passes the
// Schedule's project and slug; the stored action, not this text, marks the run.
func dailyCommand(s schedrec.Schedule, output string) string {
	return "gx schedules daily-run --output " + shellQuote(output) + " " + shellQuote(s.Project) + " " + shellQuote(s.Slug)
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// runLimit is the time limit of one running shell run. It counts from started,
// the moment the run holds its locks, so the wait before it never counts.
type runLimit struct {
	id      string
	key     Key
	started time.Time
	// waitSince is when a Cleanup run began waiting for the Check lock; the
	// limit does not tick until the wait ends. limitMu guards it and started.
	waitSince time.Time
	limit     time.Duration
	cancel    context.CancelFunc
	timedOut  atomic.Bool
	// daily marks a Daily full check run, the only action whose skip exit code
	// means Skipped.
	daily bool
	// noSlot marks a Daily run on an unchanged trunk: it does not hold the slot.
	noSlot bool
	// stamp is the lock-wait stamp file of a Daily run: its gx check child
	// writes it, as the lock is taken below the scheduler's shell. stampApplied
	// records that the wait was moved into started. limitMu guards both.
	stamp        string
	stampApplied bool
}

// Pause holds the limit from now until Resume. The caller holds limitMu, as for
// Resume, Paused and shift.
func (l *runLimit) Pause(now time.Time) { l.waitSince = now }

// Resume takes the time since Pause off the limit. With no pause in progress it
// does nothing.
func (l *runLimit) Resume(now time.Time) {
	if l.Paused() {
		l.shift(now.Sub(l.waitSince))
	}
}

// Paused reports whether a wait holds the limit.
func (l *runLimit) Paused() bool { return !l.waitSince.IsZero() }

// shift ends any pause and moves started forward by the time waited.
func (l *runLimit) shift(waited time.Duration) {
	l.started = l.started.Add(waited)
	l.waitSince = time.Time{}
}

// applyStamp reads the stamp: a wait in progress holds the limit, a finished
// one moves started forward by the time waited, once. A missing or unparsable
// stamp changes nothing.
func (l *runLimit) applyStamp() {
	waiting, held, waited := check.ReadLockStamp(l.stamp)
	switch {
	case waiting:
		l.Pause(l.started)
	case held:
		l.shift(waited)
		l.stampApplied = true
	}
}

func runLimitOf(s schedrec.Schedule) time.Duration {
	h := s.RunLimitHours
	if !(h > 0) {
		h = schedrec.DefaultRunLimitHours
	}
	return time.Duration(h * float64(time.Hour))
}

// killOverdue kills the child of each shell run past its limit. The run's own
// goroutine then marks the record failed.
func (sc *Scheduler) killOverdue(now time.Time) {
	sc.limitMu.Lock()
	defer sc.limitMu.Unlock()
	for _, l := range sc.limits {
		if l.stamp != "" && !l.stampApplied {
			l.applyStamp()
		}
		if !l.Paused() && now.Sub(l.started) >= l.limit && l.timedOut.CompareAndSwap(false, true) {
			l.cancel()
		}
	}
}

func (sc *Scheduler) runShell(req ShellRequest, l *runLimit, run func(ShellRequest) (int, error)) {
	code, err := run(req)
	l.cancel()
	sc.limitMu.Lock()
	delete(sc.limits, l.id)
	sc.limitMu.Unlock()
	if err != nil {
		sc.Log.Warn("shell run failed to run", "schedule", l.key.String(), "err", err)
	}
	status, reason, reasonText := RunPassed, "", ""
	switch {
	case l.timedOut.Load():
		status, reason = RunFailed, ReasonRunLimit
		sc.unfinished(l.key, dailyrun.TimedOut, req.OutputPath, sc.now())
	case l.daily && err == nil && code == dailyrun.SkipExitCode:
		status, reason, reasonText = RunSkipped, ReasonTrunkUnchanged, lastLine(req.OutputPath)
	case err != nil || code != 0:
		status = RunFailed
	}
	sc.record(sc.State.ShellRuns().Update(l.id, func(r *ShellRun) {
		r.Status, r.Finished, r.ExitCode, r.Reason, r.ReasonText = status, sc.now(), &code, reason, reasonText
	}), l.key)
}

// shellRunAt finds the record of the Schedule's run for one set time.
func (sc *Scheduler) shellRunAt(k Key, due time.Time) (ShellRun, bool) {
	for _, r := range sc.State.ShellRuns().Recent(k, maxFinishedRuns+1) {
		if r.SetTime.Equal(due) {
			return r, true
		}
	}
	return ShellRun{}, false
}

func (sc *Scheduler) load() float64 {
	if sc.Load != nil {
		return sc.Load()
	}
	return machine.SystemLoad()
}

func (sc *Scheduler) projectDir(project string) (string, error) {
	if sc.ProjectDir == nil {
		return "", errors.New("no project directory lookup")
	}
	return sc.ProjectDir(project)
}

// execShell runs the command with sh -c and writes its combined output to the file.
func execShell(req ShellRequest) (int, error) {
	f, err := openOutput(req.OutputPath)
	if err != nil {
		return -1, err
	}
	defer f.Close()
	cmd := exec.CommandContext(req.Ctx, "sh", "-c", req.Command)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = req.Dir, req.Env, f, f
	// SIGTERM first, so a verb can remove its throwaway worktree.
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = killGrace
	err = cmd.Run()
	if code, ok := schedrec.ExitCodeOf(err); ok {
		return code, nil
	}
	return -1, err
}
