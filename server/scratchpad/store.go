// Package scratchpad keeps the Scratchpad: one plain-text note per server, a
// JSON file of the text and its revision in its own folder of the gx state dir.
package scratchpad

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/wire/ops"
)

// Store reads and writes <stateDir>/scratchpad/scratchpad.json. A file that
// cannot be read or parsed fails both Read and Save, so it is never overwritten.
type Store struct {
	path string
	// mu is held from the read through the write of a save, so two saves at one
	// revision cannot both pass the check.
	mu sync.Mutex
}

// New builds a Store rooted in stateDir.
func New(stateDir string) *Store {
	return &Store{path: filepath.Join(stateDir, "scratchpad", "scratchpad.json")}
}

// Read returns the stored pad, the zero one when nothing was saved yet.
func (s *Store) Read() (ops.Scratchpad, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

func (s *Store) read() (ops.Scratchpad, error) {
	var pad ops.Scratchpad
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return pad, nil
	}
	if err != nil {
		return pad, err
	}
	if err := json.Unmarshal(b, &pad); err != nil {
		return ops.Scratchpad{}, fmt.Errorf("parse %s: %w", s.path, err)
	}
	return pad, nil
}

// Save stores the text at the next revision. A stale revision is a refused
// result carrying the stored pad, not an error.
func (s *Store) Save(req ops.ScratchpadSaveRequest) (ops.ScratchpadResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pad, err := s.read()
	if err != nil {
		return ops.ScratchpadResult{}, err
	}
	if pad.Revision != req.Revision {
		return ops.ScratchpadResult{Refused: true, Reason: ops.ReasonDraftRevisionConflict, Pad: &pad}, nil
	}
	pad = ops.Scratchpad{Text: req.Text, Revision: pad.Revision + 1}
	b, err := json.Marshal(pad)
	if err != nil {
		return ops.ScratchpadResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return ops.ScratchpadResult{}, err
	}
	if err := fsutil.WriteFilePrivateAtomic(s.path, b); err != nil {
		return ops.ScratchpadResult{}, err
	}
	return ops.ScratchpadResult{Pad: &pad}, nil
}
