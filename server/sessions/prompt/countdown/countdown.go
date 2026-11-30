// Package countdown holds per-session countdowns that can be cancelled or ended
// early.
package countdown

import (
	"sync"
	"time"
)

// Set holds the running countdowns, one per session. They live in memory only,
// so a restart drops them. The zero value is ready to use.
type Set struct {
	mu sync.Mutex
	by map[string]*Countdown
}

// Countdown is one running wait: Cancel closes when it must not fire, Fire when
// it must end now.
type Countdown struct {
	deadline time.Time
	Cancel   chan struct{}
	Fire     chan struct{}
}

// Release ends the session's wait as if its timer fired, and reports whether a
// countdown was running. The countdown then finishes through its usual path.
func (s *Set) Release(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.by[id]
	if c == nil {
		return false
	}
	select {
	case <-c.Fire:
	default:
		close(c.Fire)
	}
	return true
}

// Deadline is when the session's countdown ends; zero with none running.
func (s *Set) Deadline(id string) time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c := s.by[id]; c != nil {
		return c.deadline
	}
	return time.Time{}
}

// Stop ends the session's countdown and reports whether one was running. It is
// the one place a countdown is cancelled from.
func (s *Set) Stop(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.by[id]
	if c == nil {
		return false
	}
	close(c.Cancel)
	delete(s.by, id)
	return true
}

// Begin registers a countdown ending at deadline, replacing any running one.
func (s *Set) Begin(id string, deadline time.Time) *Countdown {
	s.mu.Lock()
	defer s.mu.Unlock()
	if old := s.by[id]; old != nil {
		close(old.Cancel)
	}
	if s.by == nil {
		s.by = map[string]*Countdown{}
	}
	c := &Countdown{deadline: deadline, Cancel: make(chan struct{}), Fire: make(chan struct{})}
	s.by[id] = c
	return c
}

// Finish drops c unless a newer countdown replaced it, and reports whether c
// still stood.
func (s *Set) Finish(id string, c *Countdown) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.by[id] != c {
		return false
	}
	delete(s.by, id)
	return true
}
