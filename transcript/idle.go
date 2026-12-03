package transcript

import (
	"maps"
	"sync"
	"time"
)

// IdleLimit is how long a value of an Idle may go unasked before it is dropped.
const IdleLimit = 30 * time.Minute

// Idle holds a value per key for as long as the key is in use, so a long-running
// process does not keep what nobody reads any more. Idle values are dropped by
// the next Get, not by a timer: with no calls the map does not grow either. The
// zero value is ready.
type Idle[V any] struct {
	mu      sync.Mutex
	entries map[string]*idleEntry[V]
}

type idleEntry[V any] struct {
	value V
	used  time.Time
}

// Get returns the value of key, calling create when there is none. A nil clock
// means time.Now.
func (m *Idle[V]) Get(key string, clock func() time.Time, create func() V) V {
	m.mu.Lock()
	defer m.mu.Unlock()
	if clock == nil {
		clock = time.Now
	}
	now := clock()
	if m.entries == nil {
		m.entries = map[string]*idleEntry[V]{}
	}
	maps.DeleteFunc(m.entries, func(_ string, e *idleEntry[V]) bool { return now.Sub(e.used) > IdleLimit })
	e := m.entries[key]
	if e == nil {
		e = &idleEntry[V]{value: create()}
		m.entries[key] = e
	}
	e.used = now
	return e.value
}

// Len is how many values are held.
func (m *Idle[V]) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.entries)
}
