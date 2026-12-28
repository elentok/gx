// Package switchstate keeps the model switches of sessions that are running.
package switchstate

import "sync"

// State is a hand switch whose new agent is not idle yet. Run is the run
// that agent will have.
type State struct {
	Run           int
	Model, Effort string
	// Back marks the relaunch on the old record after a failed switch; Model
	// is then the old model and Attempted the one that failed.
	Back      bool
	Attempted string
}

// Failure is the outcome of a failed switch, shown until the next one.
type Failure struct{ Attempted, Old string }

// States keeps the running switches in memory only, so a crash leaves
// no trace of one and the record stays the old one.
type States struct {
	mu     sync.Mutex
	m      map[string]State
	failed map[string]Failure
}

func (s *States) Failure(id string) (Failure, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.failed[id]
	return f, ok
}

// SetFailure records a failed switch; the zero Failure clears it.
func (s *States) SetFailure(id string, f Failure) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f == (Failure{}) {
		delete(s.failed, id)
		return
	}
	if s.failed == nil {
		s.failed = map[string]Failure{}
	}
	s.failed[id] = f
}

func (s *States) Set(id string, st State) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m == nil {
		s.m = map[string]State{}
	}
	s.m[id] = st
}

func (s *States) Get(id string) (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.m[id]
	return st, ok
}

// Take removes and returns the switch of id when its new agent is run.
func (s *States) Take(id string, run int) (State, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.m[id]
	if !ok || st.Run != run {
		return State{}, false
	}
	delete(s.m, id)
	return st, true
}

func (s *States) Clear(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.m, id)
}
