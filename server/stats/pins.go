package stats

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

const (
	pinsFileName = "stats-pins.json"
	pinBodyMax   = 4 << 10
)

// Pins is the one ordered list of pinned chart ids, shared by every device.
// Chart ids are not checked: the page ignores one that matches no card.
type Pins struct {
	// mu covers read, change and save, so concurrent writes all stick.
	mu   sync.Mutex
	path string
	ids  []string
}

// OpenPins loads the persisted pins from stateDir.
func OpenPins(stateDir string) (*Pins, error) {
	p := &Pins{path: filepath.Join(stateDir, pinsFileName), ids: []string{}}
	data, err := os.ReadFile(p.path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	var saved ops.StatsPins
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("parse %s: %w", p.path, err)
	}
	p.ids = append(p.ids, saved.IDs...)
	return p, nil
}

func (p *Pins) list() ops.StatsPins {
	p.mu.Lock()
	defer p.mu.Unlock()
	return ops.StatsPins{IDs: slices.Clone(p.ids)}
}

// set pins or unpins one chart and returns the list after it. A failed save
// leaves the list as it was.
func (p *Pins) set(req ops.StatsPinRequest) (ops.StatsPins, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if slices.Contains(p.ids, req.ID) == req.Pinned {
		return ops.StatsPins{IDs: slices.Clone(p.ids)}, nil
	}
	next := slices.Clone(p.ids)
	if req.Pinned {
		next = append(next, req.ID)
	} else {
		next = slices.DeleteFunc(next, func(id string) bool { return id == req.ID })
	}
	data, err := json.Marshal(ops.StatsPins{IDs: next})
	if err != nil {
		return ops.StatsPins{}, err
	}
	if err := fsutil.WriteFilePrivateAtomic(p.path, data); err != nil {
		return ops.StatsPins{}, err
	}
	p.ids = next
	return ops.StatsPins{IDs: slices.Clone(next)}, nil
}

func (p *Pins) read(w http.ResponseWriter, _ *http.Request) {
	wire.WriteJSON(w, p.list())
}

func (p *Pins) write(w http.ResponseWriter, r *http.Request) {
	var req ops.StatsPinRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, pinBodyMax)).Decode(&req); err != nil {
		http.Error(w, "bad JSON", http.StatusBadRequest)
		return
	}
	if req.ID == "" {
		http.Error(w, "id is required", http.StatusBadRequest)
		return
	}
	res, err := p.set(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}
