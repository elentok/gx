// Package devbuild runs a Dev build: `make install` in the Dev checkout. It
// owns the process and the state of the last build, which lives in memory only.
package devbuild

import (
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/server/procgroup"
)

// State is where the last build stands.
type State string

const (
	StateIdle    State = "idle"
	StateRunning State = "running"
	StateDone    State = "done"
	StateFailed  State = "failed"
)

// Start's refusals.
var (
	ErrNoCheckout = errors.New("devbuild: no Dev checkout")
	ErrRunning    = errors.New("devbuild: a build is already running")
)

const reasonNoMake = "make not found"

const defaultKillGrace = 5 * time.Second

// Snapshot is a copy of the builder's observable state.
type Snapshot struct {
	State State
	// ID differs on every start; empty while idle.
	ID string
	// Checkout is the build's own while it runs and for its result, and the
	// current one while idle.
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
}

// Config configures a Builder.
type Config struct {
	// Env is the build's environment; nil means the process env.
	Env []string
	// Checkout returns the current Dev checkout, "" when there is none.
	// Required.
	Checkout func() string
	// Observer is called on each state change, with no lock held.
	Observer func()
	// KillGrace is how long the build's group has between SIGTERM and SIGKILL
	// (default 5s).
	KillGrace time.Duration
}

// Builder runs one Dev build at a time.
type Builder struct {
	cfg Config

	mu      sync.Mutex
	snap    Snapshot
	started time.Time
	ended   time.Time

	// stops counts the group stops still running.
	stops sync.WaitGroup
}

// New returns an idle Builder.
func New(cfg Config) *Builder {
	if cfg.Env == nil {
		cfg.Env = os.Environ()
	}
	if cfg.KillGrace <= 0 {
		cfg.KillGrace = defaultKillGrace
	}
	return &Builder{cfg: cfg, snap: Snapshot{State: StateIdle}}
}

// Start begins a build and returns while it runs. The error is a refusal; a
// build that cannot run is a failed result.
func (b *Builder) Start() error {
	checkout := b.cfg.Checkout()
	if err := b.claim(checkout); err != nil {
		return err
	}
	// Before the launch, so no observer call for the end can overtake it.
	b.notify()

	cmd, err := b.launch(checkout)
	if err != nil {
		reason := err.Error()
		if errors.Is(err, exec.ErrNotFound) {
			reason = reasonNoMake
		}
		b.finish(StateFailed, nil, reason)
		return nil
	}
	go b.wait(cmd)
	return nil
}

// claim holds every refusal, in order of precedence, and takes the build slot in
// the same locked step.
func (b *Builder) claim(checkout string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if checkout == "" {
		return ErrNoCheckout
	}
	if b.snap.State == StateRunning {
		return ErrRunning
	}
	b.snap = Snapshot{State: StateRunning, ID: rand.Text(), Checkout: checkout}
	b.started = time.Now()
	return nil
}

func (b *Builder) launch(checkout string) (*exec.Cmd, error) {
	// exec.Command would search the process PATH, not the build's.
	path, err := brief.LookPath(b.cfg.Env, "make")
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path, "install")
	cmd.Dir = checkout
	cmd.Env = b.cfg.Env
	procgroup.Configure(cmd)
	return cmd, cmd.Start()
}

// wait ends the build when make exits, without waiting for what it left behind.
func (b *Builder) wait(cmd *exec.Cmd) {
	err := cmd.Wait()
	pgid := cmd.Process.Pid
	b.stops.Go(func() { procgroup.Stop(pgid, b.cfg.KillGrace) })

	// ExitCode is negative when a signal ended make, or it never reported.
	if state := cmd.ProcessState; state != nil && state.ExitCode() >= 0 {
		code := state.ExitCode()
		result := StateDone
		if code != 0 {
			result = StateFailed
		}
		b.finish(result, &code, "")
		return
	}
	b.finish(StateFailed, nil, "make: "+err.Error())
}

func (b *Builder) finish(state State, exitCode *int, reason string) {
	b.mu.Lock()
	b.ended = time.Now()
	b.snap.State, b.snap.ExitCode, b.snap.Reason = state, exitCode, reason
	b.snap.Duration = b.ended.Sub(b.started)
	b.mu.Unlock()
	b.notify()
}

func (b *Builder) notify() {
	if b.cfg.Observer != nil {
		b.cfg.Observer()
	}
}

// Snapshot returns the running build, else the last result, else idle.
func (b *Builder) Snapshot() Snapshot {
	b.mu.Lock()
	snap := b.snap
	switch snap.State {
	case StateRunning:
		snap.Duration = time.Since(b.started)
	case StateDone, StateFailed:
		ago := time.Since(b.ended)
		snap.EndedAgo = &ago
	}
	b.mu.Unlock()
	if snap.State == StateIdle {
		snap.Checkout = b.cfg.Checkout()
	}
	return snap
}
