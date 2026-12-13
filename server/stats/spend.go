package stats

import (
	"net/http"
	"path/filepath"
	"sort"
	"time"

	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/statsspend"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
)

// SpendReadings is the limit side of the Spend page.
type SpendReadings interface {
	SpendWindows(now time.Time, spend func(harness string, from, to time.Time) (float64, error)) ([]limits.SpendHarness, error)
}

func (s *Stats) readSpend(w http.ResponseWriter, r *http.Request) {
	out, err := s.buildSpend(r.URL.Query().Get("group"), time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, out)
}

// buildSpend is the Spend page read. group filters bars and totals only.
func (s *Stats) buildSpend(group string, now time.Time) (statsspend.Spend, error) {
	out := statsspend.Spend{Group: group, Windows: []statsspend.Window{}, Lines: []string{}, Coverage: []statsspend.DayCoverage{}, Groups: []string{}}
	if s.Readings == nil {
		return out, nil
	}
	st, err := spendstore.Open(filepath.Join(s.StateDir, spendstore.FileName))
	if err != nil {
		return out, err
	}
	defer st.Close()

	total := func(harness string, from, to time.Time) (float64, error) {
		sums, err := st.SumWindow(harness, from, to)
		var d float64
		for _, g := range sums {
			d += g.Dollars
		}
		return d, err
	}
	harnesses, err := s.Readings.SpendWindows(now, total)
	if err != nil {
		return out, err
	}

	groups := map[string]bool{}
	first := now
	for _, h := range harnesses {
		if h.Line != "" {
			out.Lines = append(out.Lines, h.Line)
		}
		for _, l := range h.Limits {
			win := statsspend.Window{
				Harness: h.Name, LimitID: l.ID, Start: l.Start, End: l.End, Open: l.Open, Percent: l.Percent,
				Bars: []statsspend.Bar{}, Segments: []statsspend.Segment{}, Outages: []statsspend.Outage{}, ResetEarly: []time.Time{},
				GapMark: l.GapMark, ShowDollars: l.ShowDollars, Dollars: l.Dollars,
				// Set for a closed window too: the page names its card by the bar size.
				BarMinutes: int(l.Bar / time.Minute),
			}
			if l.Open {
				spent, err := st.SpentWindow(h.Key, l.Start, l.End)
				if err != nil {
					return out, err
				}
				fillBars(&win, l.Bar, spent, group, groups)
				copyLine(&win, l)
				if l.Start.Before(first) {
					first = l.Start
				}
			}
			out.Windows = append(out.Windows, win)
		}
	}
	for g := range groups {
		out.Groups = append(out.Groups, g)
	}
	sort.Strings(out.Groups)

	cov, err := spendcollect.Coverage(st, first.Format(time.DateOnly), now.Format(time.DateOnly))
	if err != nil {
		return out, err
	}
	for _, c := range cov {
		out.Coverage = append(out.Coverage, statsspend.DayCoverage{Day: c.Day, Claude: c.Claude, Codex: c.Codex})
	}
	return out, nil
}

// fillBars sums the records into clock-aligned bars of the given size.
// group "" keeps every group.
func fillBars(win *statsspend.Window, unit time.Duration, spent []spendstore.Spent, group string, groups map[string]bool) {
	win.BarMinutes = int(unit / time.Minute)
	// Aligned on the local clock: Truncate would align on UTC.
	first := win.Start.Add(-(localSinceMidnight(win.Start) % unit))
	for b := first; b.Before(win.End); b = b.Add(unit) {
		win.Bars = append(win.Bars, statsspend.Bar{At: b, Groups: map[string]float64{}})
	}
	for _, r := range spent {
		groups[r.Group] = true
		if group != "" && r.Group != group {
			continue
		}
		win.Total += r.Dollars
		bar := &win.Bars[int(r.At.Sub(first)/unit)]
		bar.Dollars += r.Dollars
		bar.Groups[r.Group] += r.Dollars
	}
}

func localSinceMidnight(t time.Time) time.Duration {
	h, m, s := t.Clock()
	return time.Duration(h)*time.Hour + time.Duration(m)*time.Minute + time.Duration(s)*time.Second + time.Duration(t.Nanosecond())
}

func copyLine(win *statsspend.Window, l limits.SpendLimit) {
	for _, seg := range l.Segments {
		ws := statsspend.Segment{End: seg.End, Points: []statsspend.Point{}}
		for _, p := range seg.Points {
			ws.Points = append(ws.Points, statsspend.Point{At: p.At, Percent: p.Percent})
		}
		win.Segments = append(win.Segments, ws)
	}
	for _, o := range l.Outages {
		win.Outages = append(win.Outages, statsspend.Outage{From: o.From, To: o.To})
	}
	win.ResetEarly = append(win.ResetEarly, l.ResetEarly...)
}
