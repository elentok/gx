// Package devbuild runs a Dev build: `make install` in the Dev checkout. It
// owns the process and the state of the last build, which lives in memory only,
// and the check that the install writes what a restart starts.
package devbuild

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/lifecycle"
	"github.com/elentok/gx/server/procgroup"
)

// State is where the last build stands.
type State string

const (
	StateIdle    State = "idle"
	StateRunning State = "running"
	StateDone    State = "done"
	StateFailed  State = "failed"
	// StateCancelled is the result of every build that was asked to stop.
	StateCancelled State = "cancelled"
)

// Start's refusals. A restart under way is lifecycle.ErrRestartInProgress.
var (
	ErrNoCheckout = errors.New("devbuild: no Dev checkout")
	ErrRunning    = lifecycle.ErrBuildRunning
)

const reasonNoMake = "make not found"

const (
	defaultKillGrace      = 5 * time.Second
	defaultOutputInterval = 500 * time.Millisecond
	// outputDelay is how long make's output stays open after make exits, for
	// the last bytes to arrive. A descendant may hold it open for good.
	outputDelay = time.Second
)

// Snapshot is a copy of the builder's observable state.
type Snapshot struct {
	State State
	// ID differs on every start; empty while idle.
	ID string
	// Checkout is the build's own while it runs. A result shows only while its
	// checkout is the current one, so otherwise this is the current one.
	Checkout string
	// Duration is the elapsed time while running and the final time after.
	Duration time.Duration
	// EndedAgo is set on a result only. It is computed at each read, so a
	// client needs no clock shared with the server.
	EndedAgo *time.Duration
	// ExitCode is nil while there is no result, and on a failure that has a
	// Reason instead.
	ExitCode *int
	Reason   string
	// LogPath is the build's raw log file; empty while idle, and when the file
	// could not be created.
	LogPath string
	// Output is the build's last lines, as a terminal would show them without
	// colour.
	Output []string
}

// Config configures a Builder.
type Config struct {
	// Env is the build's environment; nil means the process env.
	Env []string
	// Checkout returns the current Dev checkout, "" when there is none.
	// Required.
	Checkout func() string
	// RestartBinary names the binary a restart would start, "" when unknown.
	// Required.
	RestartBinary func() string
	// Guard is shared with the restart; nil means one of the Builder's own.
	Guard *lifecycle.Guard
	// TargetTimeout limits the install target check (default 30s).
	TargetTimeout time.Duration
	// LogDir is the folder of the build logs. Required.
	LogDir string
	// Observer is called on each state change and, rate limited, while output
	// arrives. No lock is held.
	Observer func()
	// OutputInterval is the shortest time between two Observer calls for
	// output (default 500ms).
	OutputInterval time.Duration
	// KillGrace is how long the build's group has between SIGTERM and SIGKILL
	// (default 5s).
	KillGrace time.Duration
	// RecordPath is the file naming the running build's make, for StopLeftover;
	// empty keeps no record.
	RecordPath string
	// Log reports a record that cannot be kept; nil discards.
	Log *slog.Logger
}

// Builder runs one Dev build at a time.
type Builder struct {
	cfg Config

	// ctx ends at Close, and with it every target check.
	ctx        context.Context
	stopChecks context.CancelFunc
	// checks shares one target check among concurrent reads.
	checks singleflight.Group

	mu sync.Mutex
	// latest is the running build, else the last one; nil before the first.
	latest *build
	closed bool

	// builds counts the build without a result yet.
	builds sync.WaitGroup
	// stops counts the group stops still running.
	stops sync.WaitGroup
}

// build is the state of one Dev build. Builder.mu guards snap, out and ended.
type build struct {
	snap Snapshot
	// target is what the check at the start found.
	target Target
	// out is nil when the build has no log file.
	out     *output
	started time.Time
	ended   time.Time

	// ctx ends when the build is asked to stop. It does not descend from the
	// Builder's ctx, which StopChecks ends without cancelling the build.
	ctx    context.Context
	cancel context.CancelFunc
}

// New returns an idle Builder.
func New(cfg Config) *Builder {
	if cfg.Env == nil {
		cfg.Env = os.Environ()
	}
	if cfg.Guard == nil {
		cfg.Guard = new(lifecycle.Guard)
	}
	cfg.KillGrace = graceOrDefault(cfg.KillGrace)
	if cfg.OutputInterval <= 0 {
		cfg.OutputInterval = defaultOutputInterval
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.TargetTimeout <= 0 {
		cfg.TargetTimeout = defaultTargetTimeout
	}
	ctx, stop := context.WithCancel(context.Background())
	return &Builder{cfg: cfg, ctx: ctx, stopChecks: stop}
}

func graceOrDefault(grace time.Duration) time.Duration {
	if grace <= 0 {
		return defaultKillGrace
	}
	return grace
}

// Start begins a build and returns while it runs. The error is a refusal; a
// build that cannot run is a failed result.
func (b *Builder) Start() error {
	checkout := b.cfg.Checkout()
	// Asked first, so a start that is refused anyway runs no target check.
	if err := b.refusal(checkout); err != nil {
		return err
	}
	run, err := b.claim(checkout, b.checkTarget(checkout))
	if err != nil {
		return err
	}
	throttle := broker.NewThrottle(b.cfg.OutputInterval, b.notify)
	logErr := b.openLog(run, throttle.Trigger)
	// Before the launch, so no observer call for the end can overtake it.
	b.notify()
	if logErr != nil {
		b.finish(run, nil, StateFailed, nil, "cannot create the log file: "+logErr.Error())
		return nil
	}

	cmd, err := b.launch(run)
	if err != nil {
		run.out.close()
		reason := err.Error()
		if errors.Is(err, exec.ErrNotFound) {
			reason = reasonNoMake
		}
		b.finish(run, nil, StateFailed, nil, reason)
		return nil
	}
	// Before the wait, so make is not reaped yet and its ID is still its own.
	b.record(cmd.Process.Pid)
	go b.wait(run, cmd, throttle)
	return nil
}

// openLog creates the claimed build's log file.
func (b *Builder) openLog(run *build, onWrite func()) error {
	out, err := openOutput(b.cfg.LogDir, onWrite)
	if err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	run.out, run.snap.LogPath = out, out.f.Name()
	return nil
}

func (b *Builder) refusal(checkout string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.refusalLocked(checkout)
}

// refusalLocked holds the refusals that need no target check, in order of
// precedence. The target's comes after them.
func (b *Builder) refusalLocked(checkout string) error {
	if b.closed {
		return ErrClosed
	}
	if checkout == "" {
		return ErrNoCheckout
	}
	return b.cfg.Guard.Check()
}

// claim asks every refusal again and takes the build slot. The guard's claim
// checks once more, in one step, for a restart that came in between.
func (b *Builder) claim(checkout string, target Target) (*build, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.refusalLocked(checkout); err != nil {
		return nil, err
	}
	if target.Off.Code != "" {
		return nil, &target.Off
	}
	if err := b.cfg.Guard.ClaimBuild(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.latest = &build{
		snap:    Snapshot{State: StateRunning, ID: rand.Text(), Checkout: checkout},
		target:  target,
		started: time.Now(),
		ctx:     ctx,
		cancel:  cancel,
	}
	b.builds.Add(1)
	return b.latest, nil
}

// runningLocked reports whether a build has no result yet.
func (b *Builder) runningLocked() bool {
	return b.latest != nil && b.latest.snap.State == StateRunning
}

func (b *Builder) launch(run *build) (*exec.Cmd, error) {
	// exec.Command would search the process PATH, not the build's.
	path, err := brief.LookPath(b.cfg.Env, "make")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, "install")
	cmd.Dir = run.snap.Checkout
	cmd.Env = b.cfg.Env
	cmd.Stdout, cmd.Stderr = run.out, run.out
	cmd.WaitDelay = outputDelay
	procgroup.Configure(cmd)
	return cmd, cmd.Start()
}

// wait ends the build when make exits, without waiting for what it left behind.
// A cancelled build also waits for its group.
func (b *Builder) wait(run *build, cmd *exec.Cmd, throttle *broker.Throttle) {
	// make leads its group.
	pgid := cmd.Process.Pid
	groupGone := make(chan struct{})
	stopGroup := sync.OnceFunc(func() {
		b.stops.Go(func() {
			defer close(groupGone)
			procgroup.Stop(pgid, b.cfg.KillGrace)
		})
	})

	// With WaitDelay set, Wait may report exec.ErrWaitDelay for a make that
	// succeeded, so the exit code decides below.
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	var err error
	select {
	case err = <-exited:
	case <-run.ctx.Done():
		stopGroup()
		err = <-exited
	}
	// Before finish frees the build slot, so this cannot remove a newer build's.
	if b.cfg.RecordPath != "" {
		removeRecord(b.cfg.RecordPath, b.cfg.Log)
	}
	// finish announces whatever output a pending call would have.
	throttle.Stop()
	run.out.close()
	stopGroup()

	// ExitCode is negative when a signal ended make, or it never reported.
	if state := cmd.ProcessState; state != nil && state.ExitCode() >= 0 {
		code := state.ExitCode()
		result := StateDone
		if code != 0 {
			result = StateFailed
		}
		b.finish(run, groupGone, result, &code, "")
		return
	}
	b.finish(run, groupGone, StateFailed, nil, "make: "+err.Error())
}

// finish sets the result. A cancel accepted before this point wins over the
// passed one, once groupGone is closed; nil means make never started.
func (b *Builder) finish(run *build, groupGone <-chan struct{}, state State, exitCode *int, reason string) {
	defer b.builds.Done()
	b.mu.Lock()
	// Checked in the same locked step as the result is set, so no cancel can
	// land in between.
	if groupGone != nil && run.ctx.Err() != nil {
		b.mu.Unlock()
		<-groupGone
		b.mu.Lock()
	}
	if run.ctx.Err() != nil {
		state, exitCode, reason = StateCancelled, nil, ""
	}
	run.ended = time.Now()
	run.snap.State, run.snap.ExitCode, run.snap.Reason = state, exitCode, reason
	run.snap.Duration = run.ended.Sub(run.started)
	// With the result, so whoever reads it can start a restart or a build.
	b.cfg.Guard.ReleaseBuild()
	b.mu.Unlock()
	b.notify()
}

func (b *Builder) notify() {
	if b.cfg.Observer != nil {
		b.cfg.Observer()
	}
}

// Snapshot returns the running build, else the last result if it belongs to the
// current checkout, else idle.
func (b *Builder) Snapshot() Snapshot {
	b.mu.Lock()
	snap := Snapshot{State: StateIdle}
	var out *output
	if run := b.latest; run != nil {
		snap, out = run.snap, run.out
		if snap.State == StateRunning {
			snap.Duration = time.Since(run.started)
		} else {
			ago := time.Since(run.ended)
			snap.EndedAgo = &ago
		}
	}
	b.mu.Unlock()
	if snap.State != StateRunning {
		current := b.cfg.Checkout()
		if snap.State == StateIdle || snap.Checkout != current {
			return Snapshot{State: StateIdle, Checkout: current}
		}
	}
	if out != nil {
		snap.Output = out.tail()
	}
	return snap
}
