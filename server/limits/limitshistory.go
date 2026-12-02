package limits

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/codexsession"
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
	// codexSeen is the newest rollout time noted per Codex limit; not persisted.
	codexSeen map[string]int64
}

// openLimitHistory loads the history file; a missing or corrupt file means empty.
func openLimitHistory(stateDir string) *limitHistory {
	h := &limitHistory{path: filepath.Join(stateDir, limitHistoryFile), codexSeen: map[string]int64{}}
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

// record notes a reading received at now. It saves a sample when the raw
// percentage or the reset time differs from the limit's last sample, or when
// the last sample is an hour old. The in-memory state only moves once the save
// succeeds.
func (h *limitHistory) record(id string, w wire.LimitWindow, now int64) (saved bool, err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	next := h.state.clone()
	if !next.note(id, w, now) {
		h.state = next
		return false, nil
	}
	if err := h.save(next); err != nil {
		return false, err
	}
	return true, nil
}

// clone copies the maps. The sample slices are shared: note never writes into one.
func (s limitHistoryState) clone() limitHistoryState {
	return limitHistoryState{Samples: maps.Clone(s.Samples), Latest: maps.Clone(s.Latest)}
}

// note makes the reading the limit's latest and appends a sample when record's
// rule asks for one, which it reports.
func (s limitHistoryState) note(id string, w wire.LimitWindow, now int64) bool {
	sample := wire.LimitSample{LimitID: id, UsedPercentage: w.UsedPercentage, ResetsAt: w.ResetsAt, ReceivedAt: now}
	s.Latest[id] = sample
	samples := s.Samples[id]
	if n := len(samples); n > 0 {
		last := samples[n-1]
		unchanged := last.UsedPercentage == sample.UsedPercentage && last.ResetsAt == sample.ResetsAt
		if unchanged && now-last.ReceivedAt < limitConfirmEverySeconds {
			return false
		}
	}
	s.Samples[id] = append(samples[:len(samples):len(samples)], sample)
	return true
}

// save writes next and only then makes it the state; the caller holds mu.
func (h *limitHistory) save(next limitHistoryState) error {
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

// recordTimed stores a reading gx took itself of one provider's two limits. A
// window the report lacks loses its latest reading and keeps its samples. It
// saves on every call, since a latest reading may be the stored window itself.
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
	return h.save(next)
}

// newerCodexReading reports whether a reading seen at seen is newer than the
// last one noted for the limit, and notes it. The newest seen time lives in
// memory because the scan time stored as received-at can run ahead of a reading
// that landed in the same second; after a restart the stored received-at stands
// in for it. A reading stamped in that same second is taken: received-at is
// the scan time, so it can sit in the second of a reading that landed later.
func (h *limitHistory) newerCodexReading(id string, seen int64) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	last, ok := h.codexSeen[id]
	if !ok {
		last = h.state.Latest[id].ReceivedAt - 1
	}
	if seen <= last {
		return false
	}
	h.codexSeen[id] = seen
	return true
}

// codexLimitIDs maps the two window lengths in minutes the forecast knows to
// their limit ids; a window of any other length is not saved.
var codexLimitIDs = map[int]string{300: wire.LimitIDCodex5h, 10080: wire.LimitIDCodexWeekly}

// recordCodex saves history from one scan's Codex samples, merged across
// agents per limit: the later reset wins, and among equal resets the highest
// percentage. A limit is only noted when a reading is newer than its latest
// received-at, so an idle Codex does not get fresher. It reports whether any
// sample was saved.
func (h *limitHistory) recordCodex(samples []codexsession.UsageSample, now int64) (bool, error) {
	type reading struct {
		w    wire.LimitWindow
		seen int64
	}
	merged := map[string]reading{}
	for _, s := range samples {
		for _, cw := range s.Windows {
			id, ok := codexLimitIDs[cw.Minutes]
			if !ok {
				continue
			}
			r := reading{w: wire.LimitWindow{UsedPercentage: cw.UsedPercent, ResetsAt: cw.ResetsAt.Unix()}, seen: s.SeenAt.Unix()}
			cur, have := merged[id]
			switch {
			case !have, r.w.ResetsAt > cur.w.ResetsAt:
				merged[id] = r
			case r.w.ResetsAt == cur.w.ResetsAt:
				cur.w.UsedPercentage = max(cur.w.UsedPercentage, r.w.UsedPercentage)
				cur.seen = max(cur.seen, r.seen)
				merged[id] = cur
			}
		}
	}
	var saved bool
	var errs []error
	for _, id := range []string{wire.LimitIDCodex5h, wire.LimitIDCodexWeekly} {
		r, ok := merged[id]
		if !ok {
			continue
		}
		if !h.newerCodexReading(id, r.seen) {
			continue
		}
		s, err := h.record(id, r.w, now)
		saved = saved || s
		if err != nil {
			errs = append(errs, err)
		}
	}
	return saved, errors.Join(errs...)
}

// recordClaude saves history for each window the merge accepted.
func (h *limitHistory) recordClaude(report wire.LimitsReport, res wire.LimitsApplyResult, now int64) error {
	for _, c := range []struct {
		id  string
		in  *wire.LimitWindow
		res *wire.LimitResult
	}{
		{wire.LimitIDClaude5h, report.FiveHour, res.FiveHour},
		{wire.LimitIDClaudeWeekly, report.SevenDay, res.SevenDay},
	} {
		if c.in == nil || c.res == nil || c.res.Outcome == wire.LimitDropped {
			continue
		}
		if _, err := h.record(c.id, *c.in, now); err != nil {
			return err
		}
	}
	return nil
}
