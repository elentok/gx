package webtls

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/server/lifecycle"
)

const (
	failureFileName  = "web-handshake-failures.jsonl"
	failureMaxBytes  = 1 << 20
	failureMaxFiles  = 3
	failureRateWin   = time.Minute
	failureRowMaxAge = 7 * 24 * time.Hour
	failureRowsMax   = 100
	// failureRowsHardMax bounds the in-memory map; Rows shows only failureRowsMax.
	failureRowsHardMax = 4 * failureRowsMax
	// FailureSweepEvery is the sweep period the server uses.
	FailureSweepEvery = 10 * time.Second
)

// FailureRow is one IP + reason as shown to the person.
type FailureRow struct {
	IP       string
	Kind     FailureKind
	Alert    string
	Time     time.Time // the last line for this row
	Count    int
	Reason   string
	GoError  string // the latest Go error text
	Versions []uint16
	Groups   []tls.CurveID
}

// failureLine is one line of the failure file. A Summary line holds only
// skipped failures: its Skipped count is the whole count it adds.
type failureLine struct {
	IP       string        `json:"ip"`
	Kind     FailureKind   `json:"kind"`
	Alert    string        `json:"alert,omitempty"`
	GoError  string        `json:"err,omitempty"`
	Versions []uint16      `json:"versions,omitempty"`
	Groups   []tls.CurveID `json:"groups,omitempty"`
	Strict   bool          `json:"strict,omitempty"`
	TimeNano int64         `json:"t"`
	Skipped  int           `json:"skipped,omitempty"`
	Summary  bool          `json:"summary,omitempty"`
}

func (l failureLine) key() string { return l.IP + "\x00" + string(l.Kind) + "\x00" + l.Alert }

type failureLimit struct {
	last    time.Time // when the key's last line was written
	skipped int
	latest  failureLine // the latest skipped failure
}

// FailureStoreConfig configures a FailureStore.
type FailureStoreConfig struct {
	Dir string
	Now func() time.Time
	// SweepEvery runs Sweep on a timer. Zero means the caller sweeps.
	SweepEvery time.Duration
}

// FailureStore is the FailureSink that keeps refusals in a rotating file,
// rate limited per IP and reason, and the rows built from it.
type FailureStore struct {
	now  func() time.Time
	file *lifecycle.RotatingFile

	mu     sync.Mutex
	limits map[string]*failureLimit
	rows   map[string]*FailureRow

	stop chan struct{}
	done chan struct{}
}

// OpenFailureStore rebuilds the rows from the files in cfg.Dir and opens the
// live file for appending.
func OpenFailureStore(cfg FailureStoreConfig) (*FailureStore, error) {
	path := filepath.Join(cfg.Dir, failureFileName)
	s := &FailureStore{now: cfg.Now, limits: map[string]*failureLimit{}, rows: map[string]*FailureRow{}}
	if s.now == nil {
		s.now = time.Now
	}
	for _, p := range []string{path + ".2", path + ".1", path} {
		s.rebuildFrom(p)
	}
	f, err := lifecycle.OpenRotatingFile(path, failureMaxBytes, failureMaxFiles)
	if err != nil {
		return nil, err
	}
	s.file = f
	if cfg.SweepEvery > 0 {
		s.stop, s.done = make(chan struct{}), make(chan struct{})
		go s.sweepLoop(cfg.SweepEvery)
	}
	return s, nil
}

func (s *FailureStore) rebuildFrom(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var l failureLine
		if json.Unmarshal(sc.Bytes(), &l) == nil && l.IP != "" {
			s.apply(l)
		}
	}
	_ = sc.Err() // a damaged file loses its unread rows, never the server
	s.dropOldRows()
}

// dropOldRows removes the rows older than failureRowMaxAge.
func (s *FailureStore) dropOldRows() {
	cutoff := s.now().Add(-failureRowMaxAge)
	for k, r := range s.rows {
		if r.Time.Before(cutoff) {
			delete(s.rows, k)
		}
	}
}

// dropOldestRow removes the row with the oldest time.
func (s *FailureStore) dropOldestRow() {
	var oldK string
	var oldest *FailureRow
	for k, r := range s.rows {
		if oldest == nil || r.Time.Before(oldest.Time) {
			oldK, oldest = k, r
		}
	}
	delete(s.rows, oldK)
}

func (s *FailureStore) apply(l failureLine) {
	r := s.rows[l.key()]
	if r == nil {
		if len(s.rows) >= failureRowsHardMax {
			s.dropOldestRow()
		}
		r = &FailureRow{IP: l.IP, Kind: l.Kind, Alert: l.Alert}
		s.rows[l.key()] = r
	}
	r.Count += l.Skipped
	if !l.Summary {
		r.Count++
	}
	r.Time = time.Unix(0, l.TimeNano).UTC()
	r.GoError = l.GoError
	r.Versions, r.Groups = slices.Clone(l.Versions), slices.Clone(l.Groups)
	r.Reason = HandshakeFailure{Kind: l.Kind, Alert: l.Alert, GoError: l.GoError}.Reason()
}

func lineOf(f HandshakeFailure) failureLine {
	l := failureLine{IP: f.IP, Kind: f.Kind, Alert: f.Alert, GoError: f.GoError, Strict: f.Strict, TimeNano: f.Time.UnixNano()}
	if len(f.Versions) > 0 {
		l.Versions = slices.Clone(f.Versions)
	}
	if len(f.Groups) > 0 {
		l.Groups = slices.Clone(f.Groups)
	}
	return l
}

func (s *FailureStore) write(l failureLine) {
	b, _ := json.Marshal(l)
	_, _ = s.file.Write(append(b, '\n'))
	s.apply(l)
}

// RecordHandshakeFailure writes the failure unless its key already wrote a
// line this minute. It reports whether a line was written.
func (s *FailureStore) RecordHandshakeFailure(f HandshakeFailure) bool {
	if f.Time.IsZero() {
		f.Time = s.now()
	}
	l := lineOf(f)
	s.mu.Lock()
	defer s.mu.Unlock()
	lim := s.limits[l.key()]
	if lim != nil && f.Time.Sub(lim.last) < failureRateWin {
		lim.skipped++
		lim.latest = l
		return false
	}
	if lim == nil {
		lim = &failureLimit{}
		s.limits[l.key()] = lim
	}
	l.Skipped = lim.skipped
	lim.last, lim.skipped = f.Time, 0
	s.write(l)
	return true
}

// Sweep ends the minute of every key whose minute is over: pending skipped
// counts become one summary line, and the key leaves memory.
func (s *FailureStore) Sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, lim := range s.limits {
		if now.Sub(lim.last) >= failureRateWin {
			s.flushLocked(k, lim)
		}
	}
	s.dropOldRows()
}

func (s *FailureStore) flushLocked(k string, lim *failureLimit) {
	if lim.skipped > 0 {
		l := lim.latest
		l.Skipped, l.Summary = lim.skipped, true
		s.write(l)
	}
	delete(s.limits, k)
}

func (s *FailureStore) sweepLoop(every time.Duration) {
	defer close(s.done)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			s.Sweep()
		case <-s.stop:
			return
		}
	}
}

// Close writes the pending skipped counts and closes the file.
func (s *FailureStore) Close() error {
	if s.stop != nil {
		close(s.stop)
		<-s.done
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, lim := range s.limits {
		s.flushLocked(k, lim)
	}
	return s.file.Close()
}

// Rows returns the rows newest first: at most 100, none older than 7 days.
func (s *FailureStore) Rows() []FailureRow {
	s.mu.Lock()
	defer s.mu.Unlock()
	cutoff := s.now().Add(-failureRowMaxAge)
	rows := make([]FailureRow, 0, len(s.rows))
	for _, r := range s.rows {
		if r.Time.Before(cutoff) {
			continue
		}
		rows = append(rows, *r)
	}
	slices.SortFunc(rows, func(a, b FailureRow) int {
		if c := b.Time.Compare(a.Time); c != 0 {
			return c
		}
		return strings.Compare(a.IP+string(a.Kind)+a.Alert, b.IP+string(b.Kind)+b.Alert)
	})
	return rows[:min(len(rows), failureRowsMax)]
}
