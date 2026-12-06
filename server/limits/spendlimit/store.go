package spendlimit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/fsutil"
	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// storeFile keeps the last Spend limit, beside the Claude limits file.
const storeFile = "claude-spend-limit.json"

// Store holds the last Spend limit and persists it in the state dir.
type Store struct {
	path string

	mu    sync.Mutex
	state *wire.SpendLimit
}

// OpenStore loads the state file; a missing or corrupt file means empty.
func OpenStore(stateDir string) *Store {
	s := &Store{path: filepath.Join(stateDir, storeFile)}
	if data, err := os.ReadFile(s.path); err == nil {
		var got wire.SpendLimit
		if json.Unmarshal(data, &got) == nil {
			s.state = &got
		}
	}
	return s
}

// Apply makes l the stored Spend limit, taken at receivedAt in epoch seconds;
// nil clears it. changed is whether what a person sees differs from before.
func (s *Store) Apply(l *Limit, receivedAt int64) (changed bool, err error) {
	var next *wire.SpendLimit
	if l != nil {
		next = &wire.SpendLimit{Used: l.Used, Limit: l.Limit, Symbol: l.Symbol, Percent: l.Percent,
			Period: l.Period, ReceivedAt: receivedAt}
		if !l.ResetsAt.IsZero() {
			next.ResetsAt = l.ResetsAt.Unix()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if next == nil && s.state == nil {
		return false, nil
	}
	changed = next == nil || s.state == nil || withoutReceived(*next) != withoutReceived(*s.state)
	if next == nil {
		err = os.Remove(s.path)
		if os.IsNotExist(err) {
			err = nil
		}
	} else {
		var data []byte
		if data, err = json.Marshal(next); err == nil {
			err = fsutil.WriteFilePrivateAtomic(s.path, data)
		}
	}
	if err != nil {
		return false, err
	}
	s.state = next
	return changed, nil
}

func withoutReceived(l wire.SpendLimit) wire.SpendLimit {
	l.ReceivedAt = 0
	return l
}

// Block is a copy of the stored Spend limit, or nil when there is none.
func (s *Store) Block() *wire.SpendLimit {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state == nil {
		return nil
	}
	c := *s.state
	return &c
}
