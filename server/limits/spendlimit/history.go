package spendlimit

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/fsutil"
	wire "github.com/elentok/gx/server/wire/spendlimit"
)

// historyFile keeps every Spend limit sample, beside the Spend limit file.
const historyFile = "spend-history.json"

// confirmEverySeconds is how often an unchanged limit still saves a sample.
const confirmEverySeconds = 3600

// dayLayout is the day key of DailyAmounts. The limits package owns the same
// layout but imports this one.
const dayLayout = "2006-01-02"

// Sample is one kept reading of the Spend limit.
type Sample struct {
	Used   float64          `json:"used"`
	Limit  float64          `json:"limit"`
	Symbol string           `json:"symbol"`
	Period wire.SpendPeriod `json:"period,omitempty"`
	// ResetsAt is the reset time this reading had, 0 when it had no readable one.
	ResetsAt   int64 `json:"resets_at,omitempty"`
	ReceivedAt int64 `json:"received_at"`
}

// History holds every Spend limit sample and persists them in the state dir.
// Samples are never pruned.
type History struct {
	path string

	mu      sync.Mutex
	samples []Sample
}

// OpenHistory loads the history file; a missing or corrupt file means empty.
func OpenHistory(stateDir string) *History {
	h := &History{path: filepath.Join(stateDir, historyFile)}
	if data, err := os.ReadFile(h.path); err == nil {
		if json.Unmarshal(data, &h.samples) != nil {
			h.samples = nil
		}
	}
	return h
}

// Samples returns a copy of the samples, oldest first.
func (h *History) Samples() []Sample {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Sample(nil), h.samples...)
}

// Record takes a good reading received at now (epoch seconds). It keeps a
// sample when the reading differs from the last sample, or when that is an hour
// old or more. A nil reading keeps nothing. kept says whether a sample was added.
func (h *History) Record(l *Limit, now int64) (kept bool, err error) {
	if l == nil {
		return false, nil
	}
	s := Sample{Used: l.Used, Limit: l.Limit, Symbol: l.Symbol, Period: l.Period, ReceivedAt: now}
	if !l.ResetsAt.IsZero() {
		s.ResetsAt = l.ResetsAt.Unix()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if n := len(h.samples); n > 0 {
		last := h.samples[n-1]
		last.ReceivedAt = now
		if last == s && now-h.samples[n-1].ReceivedAt < confirmEverySeconds {
			return false, nil
		}
	}
	next := append(h.samples[:len(h.samples):len(h.samples)], s)
	if err := h.save(next); err != nil {
		return false, err
	}
	h.samples = next
	return true, nil
}

func (h *History) save(samples []Sample) error {
	data, err := json.Marshal(samples)
	if err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(h.path, data)
}

// SeedHistory writes a state dir's spend history, for fixtures.
func SeedHistory(stateDir string, samples []Sample) error {
	data, err := json.Marshal(samples)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(filepath.Join(stateDir, historyFile), data)
}

// DailyAmounts is the amount spent per local day (key 2006-01-02), from the
// samples in the newest sample's currency, and the receive time of the first of
// those samples. A rise over the previous sample counts for the later sample's
// day; a drop adds nothing and is the new baseline. A later reset time than the
// last readable one starts a period, so the whole amount counts; an earlier one
// adds nothing. A sample without a reset time moves nothing but its rise.
func DailyAmounts(samples []Sample) (days map[string]float64, firstAt int64) {
	days = map[string]float64{}
	if len(samples) == 0 {
		return days, 0
	}
	symbol := samples[len(samples)-1].Symbol
	var prev *Sample
	var lastReset int64
	for i := range samples {
		s := &samples[i]
		if s.Symbol != symbol {
			continue
		}
		if prev == nil {
			firstAt = s.ReceivedAt
		} else {
			amount := 0.0
			switch {
			case s.ResetsAt != 0 && lastReset != 0 && resetMove(lastReset, s.ResetsAt) > 0:
				amount = s.Used
			case s.ResetsAt != 0 && lastReset != 0 && resetMove(lastReset, s.ResetsAt) < 0:
			case s.Used > prev.Used:
				amount = s.Used - prev.Used
			}
			if amount > 0 {
				day := time.Unix(s.ReceivedAt, 0).In(time.Local).Format(dayLayout)
				days[day] += amount
			}
		}
		if s.ResetsAt != 0 {
			lastReset = s.ResetsAt
		}
		prev = s
	}
	return days, firstAt
}
