package stats

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendstore"
)

// sessionRef is what a name resolver sees of one session row.
type sessionRef struct {
	ID      string
	Harness string // "Claude" or "Codex"
	Group   string
	Day     time.Time // the day of the latest record, else the bar's day
}

const unknownSessions = "Unknown sessions"

// barRequest names the bar of a sessions read.
type barRequest struct {
	harness string // "claude" or "codex"
	limit   string // limit id of a limit window, "" for a range read
	at      string // bar start, unix seconds
	ranged  bool   // the window is a custom range
}

// fillSessions adds the sessions behind the requested bar to out.
func (s *Stats) fillSessions(out *statsspend.Spend, v *spendView, req barRequest) error {
	at, err := strconv.ParseInt(req.at, 10, 64)
	if err != nil {
		return stepError("sessions_at " + strconv.Quote(req.at) + " is not a bar start in unix seconds")
	}
	for i := range out.Windows {
		win := &out.Windows[i]
		if !strings.EqualFold(win.Harness, req.harness) || req.limit != win.LimitID {
			continue
		}
		for _, bar := range win.Bars {
			if bar.At.Unix() == at {
				return s.sessionsOfBar(out, v, win, bar.At, req)
			}
		}
	}
	return stepError("no bar of " + req.harness + " starts at " + req.at)
}

func (s *Stats) sessionsOfBar(out *statsspend.Spend, v *spendView, win *statsspend.Window, at time.Time, req barRequest) error {
	harness := strings.ToLower(req.harness)
	start, end, found, err := s.loadBar(win, at, req)
	if err != nil {
		return err
	}
	sessions := &statsspend.Sessions{Start: start, End: end}
	rolled := rollUp(v, harness, win.Harness, at, found)
	s.nameRows(rolled)
	sessions.Rows = make([]statsspend.SpendSession, len(rolled))
	for i, r := range rolled {
		sessions.Rows[i] = r.SpendSession
		sessions.Dollars += r.Dollars
	}
	sort.Slice(sessions.Rows, func(i, j int) bool {
		a, b := sessions.Rows[i], sessions.Rows[j]
		if a.Dollars != b.Dollars {
			return a.Dollars > b.Dollars
		}
		return a.ID < b.ID
	})
	sessions.Count = len(sessions.Rows)
	out.Sessions = sessions
	return nil
}

// loadBar reads the records of the bar, clipped to the window: the first
// and last bars of a window can reach past it, and records outside the
// window are not in the bar's dollars.
func (s *Stats) loadBar(win *statsspend.Window, at time.Time, req barRequest) (start, end time.Time, found []spendstore.SessionSpent, err error) {
	st, err := spendstore.Open(filepath.Join(s.StateDir, spendstore.FileName))
	if err != nil {
		return start, end, nil, err
	}
	defer st.Close()

	harness := strings.ToLower(req.harness)
	if req.ranged && win.BarMinutes == 24*60 {
		end = at.AddDate(0, 0, 1)
		found, err = st.SessionsDay(harness, at.Format(time.DateOnly))
		return at, end, found, err
	}
	start, end = at, at.Add(time.Duration(win.BarMinutes)*time.Minute)
	start, end = laterOf(start, win.Start), earlierOf(end, win.End)
	found, err = st.SessionsWindow(harness, start, end)
	return start, end, found, err
}

// sessionRow is one session row and what its name resolver sees of it.
// ref is nil for the unnamed "Unknown sessions" row.
type sessionRow struct {
	statsspend.SpendSession
	ref *sessionRef
}

// rollUp adds the records up into one row per session root.
func rollUp(v *spendView, harness, harnessName string, at time.Time, found []spendstore.SessionSpent) []sessionRow {
	byRoot := map[string]*sessionAcc{}
	for _, r := range found {
		if _, keep := v.add(harness, r.Group, r.Step); !keep {
			continue
		}
		acc := byRoot[r.Root]
		if acc == nil {
			acc = &sessionAcc{groups: map[string]float64{}, steps: map[string]*statsspend.SessionStep{}}
			byRoot[r.Root] = acc
		}
		acc.add(harness, r)
	}
	rows := make([]sessionRow, 0, len(byRoot))
	for root, acc := range byRoot {
		row := sessionRow{SpendSession: statsspend.SpendSession{ID: root, Dollars: acc.dollars, Latest: acc.latest, Group: acc.group(), Steps: acc.stepList()}}
		if root == "" {
			row.Name, row.Group = unknownSessions, harnessName
		} else {
			day := at
			if !acc.latest.IsZero() {
				day = acc.latest.In(at.Location())
			}
			row.ref = &sessionRef{ID: root, Harness: harnessName, Group: row.Group, Day: day}
		}
		rows = append(rows, row)
	}
	return rows
}

// nameRows gives each named row its name and link.
func (s *Stats) nameRows(rows []sessionRow) {
	namer := s.namer
	if namer == nil {
		namer = fallbackNamer{} // the Stats of a test has no resolver
	}
	var refs []sessionRef
	var targets []*sessionRow
	for i := range rows {
		if rows[i].ref != nil {
			refs = append(refs, *rows[i].ref)
			targets = append(targets, &rows[i])
		}
	}
	for i, l := range namer.Names(refs) {
		targets[i].Name, targets[i].Link = l.Name, l.Link
	}
}

// sessionAcc adds up one session's records.
type sessionAcc struct {
	dollars float64
	latest  time.Time
	groups  map[string]float64
	steps   map[string]*statsspend.SessionStep
}

func (a *sessionAcc) add(harness string, r spendstore.SessionSpent) {
	a.dollars += r.Dollars
	if r.Latest.After(a.latest) {
		a.latest = r.Latest
	}
	a.groups[r.Group] += r.Dollars
	key, label := stepEntry(harness, r.Group, r.Step)
	step := a.steps[key]
	if step == nil {
		step = &statsspend.SessionStep{Key: key, Label: label}
		a.steps[key] = step
	}
	step.Dollars += r.Dollars
}

// group is the group that holds most of the session's dollars.
func (a *sessionAcc) group() string {
	best, bestDollars := "", -1.0
	for g, d := range a.groups {
		if d > bestDollars || d == bestDollars && g < best {
			best, bestDollars = g, d
		}
	}
	return best
}

func (a *sessionAcc) stepList() []statsspend.SessionStep {
	list := make([]statsspend.SessionStep, 0, len(a.steps))
	for _, st := range a.steps {
		list = append(list, *st)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Dollars != list[j].Dollars {
			return list[i].Dollars > list[j].Dollars
		}
		return list[i].Key < list[j].Key
	})
	return list
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func earlierOf(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}
