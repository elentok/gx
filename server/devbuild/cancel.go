package devbuild

import "errors"

var (
	// ErrNoBuild is Cancel's only refusal.
	ErrNoBuild = errors.New("devbuild: no build is running")
	// ErrClosed is Start's answer after Close.
	ErrClosed = errors.New("devbuild: the server is stopping")
)

// Cancel asks the running build to stop and returns at once. The state stays
// running until the build has really stopped. A second call changes nothing.
func (b *Builder) Cancel() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.snap.State != StateRunning {
		return ErrNoBuild
	}
	b.cancelLocked()
	return nil
}

// StopChecks ends every target check, also each later one. A server stop calls
// it ahead of Close, because the requests it waits out may be waiting on a check.
func (b *Builder) StopChecks() { b.stopChecks() }

// Close cancels the running build, waits until no group stop is left, also one
// of an earlier build, and refuses every later Start.
func (b *Builder) Close() {
	b.mu.Lock()
	b.closed = true
	if b.snap.State == StateRunning {
		b.cancelLocked()
	}
	b.mu.Unlock()
	b.StopChecks()
	// builds first: a build starts its group stop before it ends.
	b.builds.Wait()
	b.stops.Wait()
}

func (b *Builder) cancelLocked() {
	if !b.cancelledLocked() {
		close(b.cancel)
	}
}

// cancelledLocked reports whether the current build was asked to stop.
func (b *Builder) cancelledLocked() bool {
	select {
	case <-b.cancel:
		return true
	default:
		return false
	}
}
