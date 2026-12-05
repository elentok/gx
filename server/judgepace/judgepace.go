// Package judgepace owns the rule that limits when new Judges start.
package judgepace

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/settings"
)

const (
	fileName = "judge-starts.json"
	window   = time.Hour
)

// Pace counts the Judge starts of the last hour, across all projects and
// harnesses, and says whether another one may start.
type Pace struct {
	path     string
	settings *settings.Holder
	now      func() time.Time

	mu sync.Mutex
	// starts is oldest first. It lives in memory too, so a failed write still
	// holds the limit until the next restart.
	starts []time.Time
}

// Answer is what the pace says about one more Judge start.
type Answer struct {
	Held bool
	// Why names the limit that holds, and Next is when it stops holding.
	Why  string
	Next time.Time
}

// Open reads the record of starts in stateDir; a missing or unreadable record
// means no starts. A nil now means time.Now.
func Open(stateDir string, st *settings.Holder, now func() time.Time) *Pace {
	if now == nil {
		now = time.Now
	}
	p := &Pace{path: filepath.Join(stateDir, fileName), settings: st, now: now}
	if data, err := os.ReadFile(p.path); err == nil {
		var starts []time.Time
		if json.Unmarshal(data, &starts) == nil {
			slices.SortFunc(starts, time.Time.Compare)
			p.starts = starts
		}
	}
	return p
}

// Ask reports whether a Judge of the harness is held now. The hourly limit is
// one count for every harness.
func (p *Pace) Ask(_ agent.AgentKind) Answer {
	limit := p.settings.Load().JudgePace().StartsPerHour
	p.mu.Lock()
	defer p.mu.Unlock()
	recent := p.recent(p.now())
	if len(recent) < limit {
		return Answer{}
	}
	return Answer{
		Held: true,
		Why:  fmt.Sprintf("the hourly limit of %d starts is reached", limit),
		// The count drops below the limit when this start leaves the window.
		Next: recent[len(recent)-limit].Add(window),
	}
}

// RecordStart counts one Judge start now.
func (p *Pace) RecordStart() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	p.starts = append(p.recent(now), now)
	data, err := json.Marshal(p.starts)
	if err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(p.path, data)
}

// recent is the starts still inside the window at now.
func (p *Pace) recent(now time.Time) []time.Time {
	i := 0
	for i < len(p.starts) && !p.starts[i].Add(window).After(now) {
		i++
	}
	return p.starts[i:]
}
