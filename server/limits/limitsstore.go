package limits

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sync"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/wire"
)

// limitsFile keeps the last Claude rate limits, beside but apart from the
// usage-gate files. Shape (a missing window is omitted):
//
//	{"five_hour": {"used_percentage": 34, "resets_at": 1790000000, "received_at": 1789990000},
//	 "seven_day": {...}}
const limitsFile = "claude-limits.json"

// limitsStore holds the last Claude limits and persists them in the state dir.
type limitsStore struct {
	path string

	mu    sync.Mutex
	state wire.LimitsReport
}

// openLimitsStore loads the state file; a missing or corrupt file means empty.
func openLimitsStore(stateDir string) *limitsStore {
	s := &limitsStore{path: filepath.Join(stateDir, limitsFile)}
	if data, err := os.ReadFile(s.path); err == nil {
		if json.Unmarshal(data, &s.state) != nil {
			s.state = wire.LimitsReport{}
		}
	}
	return s
}

// read returns a copy of the stored windows.
func (s *limitsStore) read() wire.LimitsReport {
	s.mu.Lock()
	defer s.mu.Unlock()
	return copyLimits(s.state)
}

func copyLimits(r wire.LimitsReport) wire.LimitsReport {
	var out wire.LimitsReport
	if r.FiveHour != nil {
		w := *r.FiveHour
		out.FiveHour = &w
	}
	if r.SevenDay != nil {
		w := *r.SevenDay
		out.SevenDay = &w
	}
	return out
}

// applyTimed stores a reading gx took itself at at, in epoch seconds. It is the
// real state: the stored windows become exactly the report's, even when lower or
// absent, and every call saves. A cleared window reports LimitChanged. The state
// is only updated once the save succeeds.
func (s *limitsStore) applyTimed(report wire.LimitsReport, at int64) (wire.LimitsApplyResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := copyLimits(report)
	var res wire.LimitsApplyResult
	for _, c := range []struct {
		stored, in *wire.LimitWindow
		into       **wire.LimitResult
	}{
		{s.state.FiveHour, next.FiveHour, &res.FiveHour},
		{s.state.SevenDay, next.SevenDay, &res.SevenDay},
	} {
		if c.in != nil {
			c.in.ReceivedAt = at
		}
		*c.into = timedResult(c.stored, c.in)
	}
	if err := s.save(next); err != nil {
		return wire.LimitsApplyResult{}, err
	}
	return res, nil
}

// timedResult is what replacing stored with in did; nil when both are empty.
func timedResult(stored, in *wire.LimitWindow) *wire.LimitResult {
	switch {
	case stored == nil && in == nil:
		return nil
	case stored == nil:
		return &wire.LimitResult{Outcome: wire.LimitNew}
	}
	outcome := wire.LimitChanged
	if in != nil && in.ResetsAt == stored.ResetsAt && math.Round(in.UsedPercentage) == math.Round(stored.UsedPercentage) {
		outcome = wire.LimitConfirmed
	}
	return &wire.LimitResult{Outcome: outcome, PrevReceivedAt: stored.ReceivedAt}
}

// save writes next and only then makes it the state; the caller holds mu.
func (s *limitsStore) save(next wire.LimitsReport) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := fsutil.WriteFilePrivateAtomic(s.path, data); err != nil {
		return err
	}
	s.state = next
	return nil
}
