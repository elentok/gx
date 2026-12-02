package limits

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/wire"
)

// limitHistoryFile keeps every limit sample, beside claude-limits.json.
const limitHistoryFile = "limit-history.json"

// limitConfirmEverySeconds is how often an unchanged limit still saves a
// confirming sample.
const limitConfirmEverySeconds = 3600

// limitHistoryState is the history file. Latest holds the newest reading seen
// per limit, which may be newer than its last sample.
type limitHistoryState struct {
	Samples map[string][]wire.LimitSample `json:"samples"`
	Latest  map[string]wire.LimitSample   `json:"latest"`
}

// limitHistory holds every limit sample and persists them in the state dir.
// Samples are never pruned.
type limitHistory struct {
	path string

	mu    sync.Mutex
	state limitHistoryState
}

// openLimitHistory loads the history file; a missing or corrupt file means empty.
func openLimitHistory(stateDir string) *limitHistory {
	h := &limitHistory{path: filepath.Join(stateDir, limitHistoryFile)}
	if data, err := os.ReadFile(h.path); err == nil {
		if json.Unmarshal(data, &h.state) != nil {
			h.state = limitHistoryState{}
		}
	}
	if h.state.Samples == nil {
		h.state.Samples = map[string][]wire.LimitSample{}
	}
	if h.state.Latest == nil {
		h.state.Latest = map[string]wire.LimitSample{}
	}
	return h
}

// Samples returns a copy of one limit's samples, oldest first.
func (h *limitHistory) Samples(id string) []wire.LimitSample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]wire.LimitSample(nil), h.state.Samples[id]...)
}

// FirstSampleAt is the receive time of a limit's oldest sample.
func (h *limitHistory) FirstSampleAt(id string) (int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if s := h.state.Samples[id]; len(s) > 0 {
		return s[0].ReceivedAt, true
	}
	return 0, false
}

// Latest is the newest reading seen for a limit.
func (h *limitHistory) Latest(id string) (wire.LimitSample, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	l, ok := h.state.Latest[id]
	return l, ok
}

// clone copies the maps. The sample slices are shared: note never writes into one.
func (s limitHistoryState) clone() limitHistoryState {
	return limitHistoryState{Samples: maps.Clone(s.Samples), Latest: maps.Clone(s.Latest)}
}

// note makes the reading, received at now, the limit's latest. It appends a
// sample when the raw percentage or the reset time differs from the limit's
// last sample, or when the last sample is limitConfirmEverySeconds old.
func (s limitHistoryState) note(id string, w wire.LimitWindow, now int64) {
	sample := wire.LimitSample{LimitID: id, UsedPercentage: w.UsedPercentage, ResetsAt: w.ResetsAt, ReceivedAt: now}
	s.Latest[id] = sample
	samples := s.Samples[id]
	if n := len(samples); n > 0 {
		last := samples[n-1]
		unchanged := last.UsedPercentage == sample.UsedPercentage && last.ResetsAt == sample.ResetsAt
		if unchanged && now-last.ReceivedAt < limitConfirmEverySeconds {
			return
		}
	}
	s.Samples[id] = append(samples[:len(samples):len(samples)], sample)
}

// recordTimed stores a reading gx took itself of one provider's two limits. A
// window the report lacks loses its latest reading and keeps its samples. It
// saves on every call, since a latest reading may be the stored window itself.
// The in-memory state only moves once the save succeeds.
func (h *limitHistory) recordTimed(fiveID, weeklyID string, report wire.LimitsReport, now int64) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.state.clone()
	for _, c := range []struct {
		id string
		in *wire.LimitWindow
	}{
		{fiveID, report.FiveHour},
		{weeklyID, report.SevenDay},
	} {
		if c.in == nil {
			delete(next.Latest, c.id)
			continue
		}
		next.note(c.id, *c.in, now)
	}
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFilePrivateAtomic(h.path, data); err != nil {
		return err
	}
	h.state = next
	return nil
}
