package sessioncost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tokenledger"
)

const (
	// A group jumps when its recent mean is this many times the older one and
	// this many standard errors above it.
	jumpRatio  = 1.5
	jumpErrors = 4
	// minSessions is needed on each side.
	minSessions = 5
	// Recent sessions started today or on the recentDays-1 days before; older
	// ones on the olderDays days before those.
	recentDays = 2
	olderDays  = 7
	// rearmDays is the number of full days without a jump before a group warns again.
	rearmDays     = 3
	checkInterval = time.Hour
)

// warningsFile is not part of the spend store: that one is a rebuildable cache
// (ADR 0056) and what was warned about cannot be rebuilt.
const warningsFile = "cost-warnings.json"

// Warning is a jump as the check saw it. Later cost changes leave it alone.
type Warning struct {
	Harness    string  `json:"harness"`
	Group      string  `json:"group"`
	Day        string  `json:"day"`
	RecentMean float64 `json:"recent_mean"`
	BaseMean   float64 `json:"base_mean"`
	Sent       bool    `json:"sent"`
}

type state struct {
	// LastMet is the last day each harness and group met the rule.
	LastMet  map[string]map[string]string `json:"last_met"`
	Warnings []Warning                    `json:"warnings"`
}

func loadState(stateDir string) (state, error) {
	var s state
	data, err := os.ReadFile(filepath.Join(stateDir, warningsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return state{}, fmt.Errorf("read %s: %w", warningsFile, err)
	}
	return s, nil
}

func saveState(stateDir string, s state) error {
	data, err := json.Marshal(s)
	if err == nil {
		err = fsutil.WriteFilePrivateAtomic(filepath.Join(stateDir, warningsFile), data)
	}
	if err != nil {
		return fmt.Errorf("save %s: %w", warningsFile, err)
	}
	return nil
}

// StoredWarnings is what the checks stored in stateDir.
func StoredWarnings(stateDir string) ([]Warning, error) {
	s, err := loadState(stateDir)
	return s.Warnings, err
}

// SaveWarnings replaces the stored state with these warnings, as checks on their
// days would leave it. It is for a fixture that seeds them.
func SaveWarnings(stateDir string, warnings []Warning) error {
	var s state
	for _, w := range warnings {
		s.meet(w, w.Day)
	}
	return saveState(stateDir, s)
}

// meet records that the rule held for a group on day, and adds a warning when
// the group was quiet for long enough. It reports whether s changed.
func (s *state) meet(w Warning, rearmed string) bool {
	last := s.LastMet[w.Harness][w.Group]
	if last == w.Day {
		return false
	}
	// Days are YYYY-MM-DD, so they order as strings.
	if last == "" || last <= rearmed {
		s.Warnings = append(s.Warnings, w)
	}
	if s.LastMet == nil {
		s.LastMet = map[string]map[string]string{}
	}
	if s.LastMet[w.Harness] == nil {
		s.LastMet[w.Harness] = map[string]string{}
	}
	s.LastMet[w.Harness][w.Group] = w.Day
	return true
}

// Checker looks for a jump in an Agent group's average cost per session.
type Checker struct {
	stateDir string
	now      func() time.Time
	notifier Notifier
	log      *slog.Logger

	// mu covers a whole check or send: Run and a direct call may overlap.
	mu sync.Mutex
}

// NewChecker checks the spend store in stateDir. now dates the checks of Run;
// nil means time.Now. With a nil notifier warnings stay unsent.
func NewChecker(stateDir string, now func() time.Time, notifier Notifier, log *slog.Logger) *Checker {
	if now == nil {
		now = time.Now
	}
	return &Checker{stateDir: stateDir, now: now, notifier: notifier, log: log}
}

// Run checks once every ready channel closed, then every hour until ctx ends.
func (c *Checker) Run(ctx context.Context, ready ...<-chan struct{}) {
	for _, r := range ready {
		select {
		case <-r:
		case <-ctx.Done():
			return
		}
	}
	tick := time.NewTicker(checkInterval)
	defer tick.Stop()
	for {
		if err := c.CheckAt(c.now()); err != nil {
			c.log.Error("check session cost jumps", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// CheckAt checks every group as of now and stores what it finds, in one write:
// when that fails, the next check starts from the same state.
func (c *Checker) CheckAt(now time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := loadState(c.stateDir)
	if err != nil {
		return err
	}
	st, err := spendstore.Open(filepath.Join(c.stateDir, spendstore.FileName))
	if err != nil {
		return err
	}
	defer st.Close()

	now = now.Local()
	daysAgo := func(n int) string { return now.AddDate(0, 0, -n).Format(time.DateOnly) }
	today, recentFrom := daysAgo(0), daysAgo(recentDays-1)
	// The last met day has rearmDays full days between it and today.
	rearmed := daysAgo(rearmDays + 1)
	changed := false
	for _, harness := range []string{spendstore.HarnessClaude, spendstore.HarnessCodex} {
		sessions, err := st.SessionsByStart(harness, daysAgo(recentDays+olderDays-1), today)
		if err != nil {
			return err
		}
		groups := map[string]*sides{}
		for _, ses := range sessions {
			if ses.Group == tokenledger.GroupChat || ses.Group == tokenledger.GroupOther {
				continue
			}
			g := groups[ses.Group]
			if g == nil {
				g = &sides{}
				groups[ses.Group] = g
			}
			if ses.Day < recentFrom {
				g.older = append(g.older, ses.Dollars)
				continue
			}
			g.recent = append(g.recent, ses.Dollars)
			g.startedToday = g.startedToday || ses.Day == today
		}
		for name, g := range groups {
			recent, base, jumped := g.jump()
			if jumped && s.meet(Warning{Harness: harness, Group: name, Day: today, RecentMean: recent, BaseMean: base}, rearmed) {
				changed = true
			}
		}
	}
	if changed {
		if err := saveState(c.stateDir, s); err != nil {
			return err
		}
	}
	// Also with nothing new: an earlier send may still be due.
	return c.send(s)
}

// sides are the session costs of one group.
type sides struct {
	recent, older []float64
	startedToday  bool
}

func (g *sides) jump() (recent, base float64, jumped bool) {
	if len(g.recent) < minSessions || len(g.older) < minSessions || !g.startedToday {
		return 0, 0, false
	}
	recent, base = mean(g.recent), mean(g.older)
	var squares float64
	for _, v := range g.older {
		squares += (v - base) * (v - base)
	}
	stdev := math.Sqrt(squares / float64(len(g.older)))
	// recent > 0: free sessions after free sessions meet both bounds.
	jumped = recent > 0 && recent >= jumpRatio*base &&
		recent >= base+jumpErrors*stdev/math.Sqrt(float64(len(g.recent)))
	return recent, base, jumped
}

func mean(values []float64) float64 {
	var total float64
	for _, v := range values {
		total += v
	}
	return total / float64(len(values))
}
