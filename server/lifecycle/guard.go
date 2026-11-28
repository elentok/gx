package lifecycle

import (
	"errors"
	"sync"
)

// The claims a Guard refuses.
var (
	ErrRestartInProgress = errors.New("lifecycle: a restart is under way")
	ErrBuildRunning      = errors.New("lifecycle: a Dev build is running")
)

// Guard keeps a restart and a Dev build apart, so a restart never starts a
// binary that a build is writing. The zero value is free.
type Guard struct {
	mu         sync.Mutex
	restarting bool
	building   bool
}

// ClaimRestart takes the restart side.
func (g *Guard) ClaimRestart() error { return g.claim(&g.restarting) }

// ClaimBuild takes the build side.
func (g *Guard) ClaimBuild() error { return g.claim(&g.building) }

// Check returns what a claim of either side would be refused with.
func (g *Guard) Check() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.refusalLocked()
}

// ReleaseRestart frees the restart side. A started restart is never released:
// the new server replaces this one.
func (g *Guard) ReleaseRestart() { g.release(&g.restarting) }

// ReleaseBuild frees the build side.
func (g *Guard) ReleaseBuild() { g.release(&g.building) }

func (g *Guard) claim(side *bool) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := g.refusalLocked(); err != nil {
		return err
	}
	*side = true
	return nil
}

func (g *Guard) release(side *bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	*side = false
}

func (g *Guard) refusalLocked() error {
	switch {
	case g.restarting:
		return ErrRestartInProgress
	case g.building:
		return ErrBuildRunning
	}
	return nil
}
