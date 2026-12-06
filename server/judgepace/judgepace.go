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
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/settings"
	wirelist "github.com/elentok/gx/server/wire/followuplist"
	"github.com/elentok/gx/tickets"
)

const (
	fileName = "judge-starts.json"
	window   = time.Hour
)

// Pace counts the Judge starts of the last hour, across all projects and
// harnesses, watches the harness's usage windows, and says whether another
// Judge may start.
type Pace struct {
	path     string
	settings *settings.Holder
	usage    func(agent.AgentKind) limits.NewestUsage
	now      func() time.Time

	mu sync.Mutex
	// starts is oldest first. It lives in memory too, so a failed write still
	// holds the limit until the next restart.
	starts []time.Time
}

// Answer is what the pace says about one more Judge start.
type Answer struct {
	Held  bool
	Cause wirelist.FollowUpPaceCause
	// Why names the limit or mark that holds, and Next is when it stops holding.
	Why  string
	Next time.Time
}

// Asker says whether the pace holds one judge ticket.
type Asker func(judge tickets.Address, t tickets.Ticket) Answer

// Open reads the record of starts in stateDir; a missing or unreadable record
// means no starts. A nil now means time.Now.
func Open(stateDir string, st *settings.Holder, usage func(agent.AgentKind) limits.NewestUsage, now func() time.Time) *Pace {
	if now == nil {
		now = time.Now
	}
	p := &Pace{path: filepath.Join(stateDir, fileName), settings: st, usage: usage, now: now}
	if data, err := os.ReadFile(p.path); err == nil {
		var starts []time.Time
		if json.Unmarshal(data, &starts) == nil {
			slices.SortFunc(starts, time.Time.Compare)
			p.starts = starts
		}
	}
	return p
}

// Ask reports whether a Judge of the harness is held now. When several causes
// hold, it names the one that ends last.
func (p *Pace) Ask(harness agent.AgentKind) Answer {
	pace := p.settings.Load().JudgePace()
	usage := p.usage(harness)
	now := p.now()
	answer := p.hourly(pace.StartsPerHour, now)
	for _, c := range []struct {
		name   string
		cause  wirelist.FollowUpPaceCause
		mark   int
		window *limits.NewestWindow
	}{
		{"5-hour", wirelist.FollowUpPaceCauseFiveHourMark, pace.FiveHourStopMark, usage.FiveHour},
		{"weekly", wirelist.FollowUpPaceCauseWeeklyMark, pace.WeeklyStopMark, usage.Weekly},
		{"spend", wirelist.FollowUpPaceCauseSpendMark, pace.SpendStopMark, usage.Spend},
	} {
		w := c.window
		if w == nil || w.UsedPercentage < float64(c.mark) {
			continue
		}
		why := fmt.Sprintf("the %s mark of %d%% is reached (%.0f%% of the %s window)",
			c.name, c.mark, w.UsedPercentage, w.Name)
		if c.cause == wirelist.FollowUpPaceCauseSpendMark {
			why = fmt.Sprintf("the spend mark of %d%% is reached (%.0f%% of the spend limit)", c.mark, w.UsedPercentage)
			// No reset time: it holds until a reading is below the mark, with no next start.
			if w.ResetsAt == 0 {
				if !answer.Held {
					answer = Answer{Held: true, Cause: c.cause, Why: why}
				}
				continue
			}
		}
		// A reset already past is never after the zero Next, nor ahead of now.
		if reset := time.Unix(w.ResetsAt, 0); reset.After(now) && reset.After(answer.Next) {
			answer = Answer{Held: true, Cause: c.cause, Why: why, Next: reset}
		}
	}
	return answer
}

// hourly is the hourly limit's answer; it is one count for every harness.
func (p *Pace) hourly(limit int, now time.Time) Answer {
	p.mu.Lock()
	defer p.mu.Unlock()
	recent := p.recent(now)
	if len(recent) < limit {
		return Answer{}
	}
	noun := "starts"
	if limit == 1 {
		noun = "start"
	}
	return Answer{
		Held:  true,
		Cause: wirelist.FollowUpPaceCauseHourlyLimit,
		Why:   fmt.Sprintf("the hourly limit of %d %s is reached", limit, noun),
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
